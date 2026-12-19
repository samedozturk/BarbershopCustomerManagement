package expo.modules.faceguide

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Matrix
import android.os.SystemClock
import android.util.Base64
import android.util.Size
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.core.content.ContextCompat
import androidx.lifecycle.LifecycleOwner
import com.google.android.gms.tasks.Tasks
import com.google.mlkit.vision.common.InputImage
import com.google.mlkit.vision.face.FaceDetection
import com.google.mlkit.vision.face.FaceDetectorOptions
import expo.modules.kotlin.AppContext
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import expo.modules.kotlin.viewevent.EventDispatcher
import expo.modules.kotlin.views.ExpoView
import java.io.ByteArrayOutputStream
import java.util.concurrent.Executors

class FaceGuideModule : Module() {
  override fun definition() = ModuleDefinition {
    Name("FaceGuide")
    View(FaceGuideView::class) {
      Events("onObservation")
      OnViewDestroys { view -> view.release() }
    }
  }
}

class FaceGuideView(context: Context, appContext: AppContext) : ExpoView(context, appContext) {
  override val shouldUseAndroidLayout = true
  private val onObservation by EventDispatcher<Map<String, Any>>()
  private val displayView = PreviewView(context).apply {
    implementationMode = PreviewView.ImplementationMode.COMPATIBLE
    scaleType = PreviewView.ScaleType.FIT_CENTER
  }
  private val worker = Executors.newSingleThreadExecutor()
  private val detector = FaceDetection.getClient(
    FaceDetectorOptions.Builder().enableTracking().build()
  )
  private val preview = Preview.Builder().build()
  private val analysis = ImageAnalysis.Builder()
    .setTargetResolution(Size(640, 480))
    .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
    .build()
  private var provider: ProcessCameraProvider? = null
  private var lastFrame = 0L
  private var released = false

  init {
    addView(displayView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
  }

  override fun onAttachedToWindow() {
    super.onAttachedToWindow()
    if (released) return
    val future = ProcessCameraProvider.getInstance(context)
    future.addListener({
      if (isAttachedToWindow && !released) {
        try {
          val owner = appContext.currentActivity as LifecycleOwner
          val camera = future.get()
          provider = camera
          preview.setSurfaceProvider(displayView.surfaceProvider)
          analysis.setAnalyzer(worker, ::analyze)
          camera.bindToLifecycle(owner, CameraSelector.DEFAULT_FRONT_CAMERA, preview, analysis)
        } catch (_: Exception) {
          onObservation(mapOf("error" to true))
        }
      }
    }, ContextCompat.getMainExecutor(context))
  }

  private fun analyze(frame: ImageProxy) {
    try {
      val now = SystemClock.elapsedRealtime()
      if (now - lastFrame < 150) return
      lastFrame = now
      val raw = frame.toBitmap()
      val rotation = Matrix().apply { postRotate(frame.imageInfo.rotationDegrees.toFloat()) }
      val bitmap = Bitmap.createBitmap(raw, 0, 0, raw.width, raw.height, rotation, false)
      val faces = Tasks.await(detector.process(InputImage.fromBitmap(bitmap, 0)))
      val data = mutableMapOf<String, Any>("count" to faces.size)
      faces.singleOrNull()?.let { face ->
        val bounds = face.boundingBox
        data["x"] = bounds.exactCenterX() / bitmap.width
        data["y"] = bounds.exactCenterY() / bitmap.height
        data["width"] = bounds.width().toFloat() / bitmap.width
        data["yaw"] = face.headEulerAngleY
        data["roll"] = face.headEulerAngleZ
        data["track"] = face.trackingId ?: -1
        val jpeg = ByteArrayOutputStream()
        bitmap.compress(Bitmap.CompressFormat.JPEG, 86, jpeg)
        data["jpeg"] = Base64.encodeToString(jpeg.toByteArray(), Base64.NO_WRAP)
      }
      post { if (!released && isAttachedToWindow) onObservation(data) }
    } catch (_: Exception) {
      post { if (!released) onObservation(mapOf("error" to true)) }
    } finally {
      frame.close()
    }
  }

  override fun onDetachedFromWindow() {
    analysis.clearAnalyzer()
    provider?.unbind(preview, analysis)
    super.onDetachedFromWindow()
  }

  fun release() {
    if (released) return
    released = true
    analysis.clearAnalyzer()
    provider?.unbind(preview, analysis)
    worker.execute { detector.close() }
    worker.shutdown()
  }
}

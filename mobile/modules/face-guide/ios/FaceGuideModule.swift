@preconcurrency import ExpoModulesCore
import AVFoundation
import Vision
import UIKit

public class FaceGuideModule: Module {
  public func definition() -> ModuleDefinition {
    Name("FaceGuide")
    View(FaceGuideView.self) {
      Events("onObservation")
    }
  }
}

final class FaceGuideView: ExpoView, AVCaptureVideoDataOutputSampleBufferDelegate {
  private let onObservation = EventDispatcher()
  private let session = AVCaptureSession()
  private let queue = DispatchQueue(label: "employee.face.guide")
  private let images = CIContext()
  private lazy var preview = AVCaptureVideoPreviewLayer(session: session)
  private var previous = CMTime.invalid

  required init(appContext: AppContext? = nil) {
    super.init(appContext: appContext)
    preview.videoGravity = .resizeAspect
    layer.addSublayer(preview)
  }

  override func layoutSubviews() {
    super.layoutSubviews()
    preview.frame = bounds
    preview.connection?.videoOrientation = .portrait
  }

  override func didMoveToWindow() {
    super.didMoveToWindow()
    let visible = window != nil
    queue.async { [self] in
      guard visible else {
        session.stopRunning()
        return
      }
      if session.inputs.isEmpty {
        guard let device = AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: .front),
              let input = try? AVCaptureDeviceInput(device: device), session.canAddInput(input)
        else { emit(["error": true]); return }
        session.sessionPreset = .vga640x480
        session.addInput(input)
        let output = AVCaptureVideoDataOutput()
        output.alwaysDiscardsLateVideoFrames = true
        output.setSampleBufferDelegate(self, queue: queue)
        guard session.canAddOutput(output) else { emit(["error": true]); return }
        session.addOutput(output)
        let connection = output.connection(with: .video)
        connection?.videoOrientation = .portrait
        connection?.automaticallyAdjustsVideoMirroring = false
        connection?.isVideoMirrored = false
      }
      session.startRunning()
    }
  }

  private func emit(_ data: [String: Any]) {
    DispatchQueue.main.async { [weak self] in
      guard let self, self.window != nil else { return }
      self.onObservation(data)
    }
  }

  func captureOutput(_ output: AVCaptureOutput, didOutput buffer: CMSampleBuffer,
                     from connection: AVCaptureConnection) {
    let time = CMSampleBufferGetPresentationTimeStamp(buffer)
    guard !previous.isValid || (time - previous).seconds >= 0.15,
          let pixels = CMSampleBufferGetImageBuffer(buffer) else { return }
    previous = time
    let request = VNDetectFaceRectanglesRequest()
    do {
      try VNImageRequestHandler(cvPixelBuffer: pixels, options: [:]).perform([request])
      let faces = request.results ?? []
      guard faces.count == 1, let face = faces.first, let yaw = face.yaw else {
        emit(["count": faces.count > 1 ? faces.count : 0])
        return
      }
      let image = CIImage(cvPixelBuffer: pixels)
      guard let rendered = images.createCGImage(image, from: image.extent),
            let jpeg = UIImage(cgImage: rendered).jpegData(compressionQuality: 0.86) else { return }
      emit(["count": 1, "x": face.boundingBox.midX, "y": 1 - face.boundingBox.midY,
            "width": face.boundingBox.width, "yaw": yaw.doubleValue * 180 / .pi,
            "roll": (face.roll?.doubleValue ?? 0) * 180 / .pi, "jpeg": jpeg.base64EncodedString()])
    } catch {
      emit(["error": true])
    }
  }
}

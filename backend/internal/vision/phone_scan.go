package vision

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"image/jpeg"
	"io"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"barbershop/internal/auth"
	"github.com/jackc/pgx/v5"
)

const maxFrameBytes = 900 << 10

type phoneScanResult struct {
	Version string      `json:"model_version"`
	Samples [][]float64 `json:"embeddings"`
	Error   string      `json:"error_code"`
}

type phoneScan struct {
	id         string
	membership int64
	frames     [][]byte
	answer     chan phoneScanResult
	cancel     chan struct{}
}

type ScanQueue struct {
	live liveStore
	mu   sync.Mutex
	jobs map[string]*phoneScan
}

func NewScanQueue() *ScanQueue {
	return &ScanQueue{jobs: make(map[string]*phoneScan)}
}

func (q *ScanQueue) reserve(membership int64) (*phoneScan, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.jobs) >= 4 {
		return nil, apiError{503, "scan_unavailable"}
	}
	for _, job := range q.jobs {
		if job.membership == membership {
			return nil, apiError{409, "enrollment_busy"}
		}
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	job := &phoneScan{id: hex.EncodeToString(raw[:]), membership: membership, answer: make(chan phoneScanResult, 1), cancel: make(chan struct{})}
	q.jobs[job.id] = job
	return job, nil
}

func (q *ScanQueue) cancelMembership(membership int64) {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for id, job := range q.jobs {
		if job.membership == membership {
			close(job.cancel)
			delete(q.jobs, id)
		}
	}
}

func (h handler) takePhoneScan(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.scans != nil {
		h.scans.mu.Lock()
		for _, job := range h.scans.jobs {
			if job.frames != nil {
				frames := job.frames
				job.frames = nil
				id := job.id
				h.scans.mu.Unlock()
				write(w, 200, map[string]any{"id": id, "frames": frames})
				return
			}
		}
		h.scans.mu.Unlock()
	}
	write(w, 200, nil)
}

func (h handler) completePhoneScan(w http.ResponseWriter, r *http.Request) {
	var answer phoneScanResult
	if err := decode(w, r, &answer); err != nil {
		writeError(w, r, err)
		return
	}
	if h.scans != nil {
		h.scans.mu.Lock()
		defer h.scans.mu.Unlock()
		job := h.scans.jobs[r.PathValue("id")]
		if job != nil {
			select {
			case job.answer <- answer:
			default:
			}
		}
	}
	write(w, 200, nil)
}

func readScan(w http.ResponseWriter, r *http.Request) (int64, [][]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		return 0, nil, badInput
	}
	revision := int64(-1)
	var frames [][]byte
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, nil, badInput
		}
		switch part.FormName() {
		case "revision":
			if revision >= 0 {
				return 0, nil, badInput
			}
			raw, err := io.ReadAll(io.LimitReader(part, 21))
			if err != nil {
				return 0, nil, badInput
			}
			revision, err = strconv.ParseInt(string(raw), 10, 64)
			if err != nil || revision < 0 {
				return 0, nil, badInput
			}
		case "frame":
			if len(frames) == 5 {
				return 0, nil, badInput
			}
			raw, err := io.ReadAll(io.LimitReader(part, maxFrameBytes+1))
			if err != nil || len(raw) > maxFrameBytes {
				return 0, nil, badInput
			}
			shape, err := jpeg.DecodeConfig(bytes.NewReader(raw))
			if err != nil || int64(shape.Width)*int64(shape.Height) > 2_000_000 {
				return 0, nil, badInput
			}
			frames = append(frames, raw)
		default:
			return 0, nil, badInput
		}
	}
	if revision < 0 || len(frames) != 5 {
		return 0, nil, badInput
	}
	return revision, frames, nil
}

func scanVectors(answer phoneScanResult) ([]string, error) {
	switch answer.Error {
	case "no_face", "ambiguous_face", "low_quality", "poor_light", "blurry_face":
		return nil, apiError{400, answer.Error}
	case "model_unavailable":
		return nil, apiError{503, answer.Error}
	case "":
	default:
		return nil, badInput
	}
	if len(answer.Samples) < 3 || len(answer.Samples) > 5 {
		return nil, apiError{400, "low_quality"}
	}
	var vectors []string
	for i, sample := range answer.Samples {
		vector, ok := embedding(answer.Version, sample)
		if !ok {
			return nil, badInput
		}
		for _, saved := range answer.Samples[:i] {
			var dot, left, right float64
			for k, value := range sample {
				dot += value * saved[k]
				left += value * value
				right += saved[k] * saved[k]
			}
			if 1-dot/math.Sqrt(left*right) > 0.55 {
				return nil, apiError{400, "ambiguous_face"}
			}
		}
		vectors = append(vectors, vector)
	}
	return vectors, nil
}

func (h handler) scanEmployeeFace(w http.ResponseWriter, r *http.Request) {
	state, err := h.runPhoneScan(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	write(w, 200, state)
}

func (h handler) runPhoneScan(w http.ResponseWriter, r *http.Request) (employeeFaceStatus, error) {
	var state employeeFaceStatus
	business := id(r.PathValue("businessID"))
	user, ok := auth.UserID(r.Context())
	if !ok {
		return state, forbidden
	}
	if business <= 0 {
		return state, badInput
	}
	if h.scans == nil {
		return state, apiError{503, "scan_unavailable"}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	// Limit slow uploads as well as vision processing.
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(12 * time.Second))
	defer controller.SetReadDeadline(time.Time{})
	update := func(lock string, fn func(pgx.Tx, member) error) error {
		tx, err := h.db.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(context.Background())
		if err := lockBusiness(ctx, tx, business); err != nil {
			return err
		}
		m, err := lockActiveMember(ctx, tx, business, user, lock)
		if err != nil {
			return err
		}
		if err := fn(tx, m); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	var job *phoneScan
	defer func() {
		if job != nil {
			h.scans.mu.Lock()
			delete(h.scans.jobs, job.id)
			h.scans.mu.Unlock()
		}
	}()
	if err := update("FOR SHARE", func(tx pgx.Tx, m member) error {
		var err error
		state, err = readEmployeeFace(ctx, tx, business, m.ID)
		if err != nil {
			return err
		}
		job, err = h.scans.reserve(m.ID)
		return err
	}); err != nil {
		return state, err
	}
	revision, frames, err := readScan(w, r)
	if err != nil {
		return state, err
	}
	conflict := apiError{409, "employee_face_changed"}
	if revision != state.Revision {
		return state, conflict
	}
	h.scans.mu.Lock()
	job.frames = frames
	h.scans.mu.Unlock()
	var answer phoneScanResult
	select {
	case answer = <-job.answer:
	case <-job.cancel:
		return state, conflict
	case <-ctx.Done():
		return state, apiError{503, "scan_unavailable"}
	}
	vectors, err := scanVectors(answer)
	if err != nil {
		return state, err
	}
	err = update("FOR UPDATE", func(tx pgx.Tx, m member) error {
		current, err := readEmployeeFace(ctx, tx, business, m.ID)
		if err != nil {
			return err
		}
		if current.Revision != revision || m.ID != job.membership {
			return conflict
		}
		version := modelVersion
		if err := replaceEmployeeFaces(ctx, tx, business, m.ID, version, vectors); err != nil {
			return err
		}
		if err := advanceEmployeeFace(ctx, tx, business, m.ID, &version); err != nil {
			return err
		}
		state, err = readEmployeeFace(ctx, tx, business, m.ID)
		return err
	})
	return state, err
}

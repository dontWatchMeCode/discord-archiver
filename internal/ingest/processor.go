package ingest

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type Processor struct {
	logger  *slog.Logger
	service *Service
	jobs    chan job
	mu      sync.RWMutex
	closed  bool
	wg      sync.WaitGroup
}

type job interface {
	run(context.Context, *Service) (string, int, error)
}

type RESTJob struct {
	URL        string
	Body       []byte
	ObservedAt time.Time
}

type GatewayJob struct {
	Payload    []byte
	ObservedAt time.Time
}

func NewProcessor(logger *slog.Logger, service *Service, workers int, queueSize int) *Processor {
	if workers <= 0 {
		workers = 2
	}
	if queueSize <= 0 {
		queueSize = 1024
	}
	p := &Processor{
		logger:  logger,
		service: service,
		jobs:    make(chan job, queueSize),
	}
	for i := 0; i < workers; i++ {
		p.wg.Add(1)
		go p.worker()
	}
	return p
}

func (p *Processor) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	close(p.jobs)
	p.mu.Unlock()
	p.wg.Wait()
}

func (p *Processor) EnqueueREST(url string, body []byte, observedAt time.Time) {
	p.enqueue(RESTJob{URL: url, Body: append([]byte(nil), body...), ObservedAt: observedAt})
}

func (p *Processor) EnqueueGatewayPayload(payload []byte, observedAt time.Time) {
	p.enqueue(GatewayJob{Payload: append([]byte(nil), payload...), ObservedAt: observedAt})
}

func (p *Processor) enqueue(j job) {
	p.mu.RLock()
	if p.closed {
		p.mu.RUnlock()
		return
	}
	select {
	case p.jobs <- j:
	default:
		p.mu.RUnlock()
		p.logger.Warn("dropping ingest job due to full queue")
		return
	}
	p.mu.RUnlock()
}

func (p *Processor) worker() {
	defer p.wg.Done()
	ctx := context.Background()
	for j := range p.jobs {
		kind, count, err := j.run(ctx, p.service)
		if err != nil {
			p.logger.Warn("async ingest failed", "error", err)
			continue
		}
		if count > 0 {
			p.logger.Info("archived discord data", "kind", kind, "count", count)
		}
	}
}

func (j RESTJob) run(ctx context.Context, service *Service) (string, int, error) {
	return service.IngestRESTResponse(ctx, j.URL, j.Body, j.ObservedAt)
}

func (j GatewayJob) run(ctx context.Context, service *Service) (string, int, error) {
	count, err := service.IngestGatewayPayload(ctx, j.Payload, j.ObservedAt)
	return "gateway", count, err
}

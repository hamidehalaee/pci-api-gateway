package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hamilton/pci-api-gateway/internal/audit/application"
	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
)

type ReadinessChecker interface {
	Ready(ctx context.Context) map[string]error
}

type Handler struct {
	service   *application.Service
	readiness ReadinessChecker
}

func NewRouter(service *application.Service, readiness ReadinessChecker) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(noBodyLogger())

	handler := &Handler{service: service, readiness: readiness}
	router.GET("/health", handler.health)
	router.GET("/ready", handler.ready)
	router.POST("/audit-events", handler.create)
	router.POST("/audit-events/async", handler.createAsync)
	router.GET("/audit-events/:id", handler.getByID)
	router.GET("/audit-events", handler.query)

	return router
}

func (h *Handler) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *Handler) ready(c *gin.Context) {
	if h.readiness == nil {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	checks := h.readiness.Ready(ctx)
	response := gin.H{"status": "ok", "checks": gin.H{}}
	status := http.StatusOK
	for name, err := range checks {
		if err != nil {
			status = http.StatusServiceUnavailable
			response["status"] = "degraded"
			response["checks"].(gin.H)[name] = "failed"
			continue
		}
		response["checks"].(gin.H)[name] = "ok"
	}
	c.JSON(status, response)
}

func (h *Handler) create(c *gin.Context) {
	var req application.CreateAuditEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, domain.ErrInvalidPayload)
		return
	}

	event, err := h.service.CreateAuditEvent(c.Request.Context(), req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, event)
}

func (h *Handler) createAsync(c *gin.Context) {
	var req application.CreateAuditEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, domain.ErrInvalidPayload)
		return
	}

	event, err := h.service.CreateAuditEventAsync(c.Request.Context(), req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, event)
}

func (h *Handler) getByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeError(c, domain.ErrInvalidPayload)
		return
	}

	event, err := h.service.GetAuditEventByID(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, event)
}

func (h *Handler) query(c *gin.Context) {
	filter := domain.QueryFilter{
		EntityType:    c.Query("entityType"),
		EntityID:      c.Query("entityId"),
		ActorID:       c.Query("actorId"),
		ActorType:     c.Query("actorType"),
		CorrelationID: c.Query("correlationId"),
		TraceID:       c.Query("traceId"),
		Action:        domain.Action(c.Query("action")),
		Limit:         parseInt(c.Query("limit")),
		Offset:        parseInt(c.Query("offset")),
	}

	if from := c.Query("fromDate"); from != "" {
		parsed, err := time.Parse(time.RFC3339, from)
		if err != nil {
			writeError(c, domain.ErrInvalidPayload)
			return
		}
		filter.FromDate = &parsed
	}
	if to := c.Query("toDate"); to != "" {
		parsed, err := time.Parse(time.RFC3339, to)
		if err != nil {
			writeError(c, domain.ErrInvalidPayload)
			return
		}
		filter.ToDate = &parsed
	}

	events, err := h.service.QueryAuditEvents(c.Request.Context(), filter)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": events})
}

func noBodyLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		gin.DefaultWriter.Write([]byte(
			time.Now().UTC().Format(time.RFC3339) +
				" method=" + c.Request.Method +
				" path=" + c.FullPath() +
				" status=" + strconv.Itoa(c.Writer.Status()) +
				" latency_ms=" + strconv.FormatInt(time.Since(started).Milliseconds(), 10) +
				"\n",
		))
	}
}

func writeError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	message := "internal error"

	switch {
	case errors.Is(err, domain.ErrCVVDetected),
		errors.Is(err, domain.ErrUnsafePANDetected),
		errors.Is(err, domain.ErrInvalidAction),
		errors.Is(err, domain.ErrInvalidPayload):
		status = http.StatusBadRequest
		message = err.Error()
	case errors.Is(err, domain.ErrAuditEventNotFound):
		status = http.StatusNotFound
		message = err.Error()
	case errors.Is(err, domain.ErrDuplicateIdempotencyKey):
		status = http.StatusConflict
		message = err.Error()
	case errors.Is(err, domain.ErrRateLimitExceeded):
		status = http.StatusTooManyRequests
		message = err.Error()
	case errors.Is(err, domain.ErrMessagePublishFailed):
		status = http.StatusInternalServerError
		message = err.Error()
	}

	c.JSON(status, gin.H{"error": message})
}

func parseInt(value string) int {
	if value == "" {
		return 0
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}

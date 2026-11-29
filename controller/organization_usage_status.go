package controller

import (
	"errors"
	"strconv"

	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// Track an existing target without registration, admission, retry or enqueue.
// Old published payloads remain readable by ID with the same authorized scope.
func organizationUsageSnapshotStatus(c *gin.Context, request model.OrganizationUsageRequest) (*organizationUsageResponse, error) {
	id, err := strconv.ParseInt(c.Query("snapshot_id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, errors.New("invalid usage snapshot id")
	}
	snapshot, err := model.GetOrganizationUsageSnapshot(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	if snapshot.OrganizationId != request.OrganizationId || snapshot.RangeStart != request.RangeStart ||
		snapshot.RangeEnd != request.EffectiveEnd || snapshot.ScopeHash != model.OrganizationUsageScopeHash(request.Scope) ||
		snapshot.Version > model.OrganizationUsageCalculationVersion ||
		(snapshot.Version < model.OrganizationUsageCalculationVersion && snapshot.PayloadGeneration == 0) {
		return nil, errors.New("usage snapshot does not match this query")
	}
	if snapshot.Version < model.OrganizationUsageCalculationVersion {
		response := newOrganizationUsageResponse(organizationUsageStatusQueued)
		response.RangeStart, response.RangeEnd, response.RequestedEnd = snapshot.RangeStart, snapshot.RangeEnd, request.RequestedEnd
		if reason := organizationUsagePauseReason(request.OrganizationId); reason != "" {
			response.Status, response.QueueReason = organizationUsageStatusPaused, reason
		}
		organizationUsageAttachPayload(snapshot, response)
		return response, nil
	}
	return organizationUsageSnapshotResponse(c, request, snapshot), nil
}

func organizationUsagePauseReason(organizationId int) string {
	if model.OrganizationUsageBuildPaused() {
		return "usage builds paused"
	}
	if !model.OrganizationUsageBuildAllowedFor(organizationId) {
		return "organization not enabled for usage builds"
	}
	return ""
}

// Registration and read-only tracking project the same payload and pause state.
// A pause changes the response, never the persisted build or its progress.
func organizationUsageSnapshotResponse(c *gin.Context, request model.OrganizationUsageRequest, snapshot *model.OrganizationUsageSnapshot) *organizationUsageResponse {
	response := organizationUsageResponseFrom(snapshot)
	organizationUsageAttachPayload(snapshot, response)
	if response.Payload == nil {
		organizationUsageAttachExisting(c, request, response)
	}
	if snapshot.Status != model.OrganizationUsageStatusBuilding {
		return response
	}
	if reason := organizationUsagePauseReason(request.OrganizationId); response.Status == model.OrganizationUsageStatusBuilding && reason != "" {
		response.Status = organizationUsageStatusPaused
		response.QueueReason = reason
	}
	return response
}

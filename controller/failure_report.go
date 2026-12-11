package controller

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/failurereport"
	"github.com/gin-gonic/gin"
)

const remoteArchiveReadTimeout = 5 * time.Second

func GetFailureReport(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	id, partID := c.Param("id"), c.Query("part")
	download := c.Query("download") == "1"
	raw := c.Query("raw") == "1"
	var fields model.AuditFields
	if partID != "" {
		fields = model.AuditFields{}
		if failurereport.ValidID(id) {
			fields["archive_request_id"] = id
		}
		action := "failure_report.preview"
		if download {
			action = "failure_report.download"
		} else if raw {
			action = "failure_report.raw"
		}
		defer func() {
			status := c.Writer.Status()
			model.RecordAuditLog(c, model.AuditLog{
				UserId: c.GetInt("id"), ActorRole: common.RoleRootUser,
				Category: model.AuditCategorySecurity, Action: action, Success: status >= 200 && status < 300, Status: status,
				Other: model.AuditOther{RootInfo: fields},
			})
		}()
	}
	release, ok := failurereport.AcquireRead()
	if !ok {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(c.Request.Context(), remoteArchiveReadTimeout)
	defer cancel()
	f, report, offset, err := failurereport.OpenRemote(ctx, id)
	if errors.Is(err, fs.ErrNotExist) {
		c.Status(http.StatusNotFound)
		return
	}
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if partID == "" {
		c.JSON(http.StatusOK, report)
		return
	}
	index, err := strconv.Atoi(partID)
	if err != nil || index < 0 || index >= len(report.Parts) || report.Parts[index].Length == 0 {
		c.Status(http.StatusNotFound)
		return
	}
	part := report.Parts[index]
	fields["direction"] = part.Direction
	if report.Expired() {
		c.Status(http.StatusNotFound)
		return
	}
	section := io.NewSectionReader(f, offset+part.Offset, int64(part.Length))
	if !raw && !download {
		if preview, ok := failurereport.Preview(part, section); ok {
			c.Data(http.StatusOK, "application/json; charset=utf-8", preview)
		} else {
			c.Status(http.StatusNoContent)
		}
		return
	}
	if download {
		c.Header("Content-Disposition", `attachment; filename="failure-report.txt"`)
	}
	c.DataFromReader(http.StatusOK, int64(part.Length), "text/plain; charset=utf-8", section, nil)
}

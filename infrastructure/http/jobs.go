package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appjobs "github.com/adirkuhn/b3core/application/jobs"
	"github.com/adirkuhn/b3core/domain/jobs"
)

type jobRunRequest struct {
	Date string `json:"date" validate:"omitempty,datetime=2006-01-02"`
}

type jobRunRequested struct {
	ID uuid.UUID `json:"id"`
}

type jobRunView struct {
	ID            uuid.UUID  `json:"id"`
	URI           string     `json:"uri"`
	Job           string     `json:"job"`
	ReferenceDate string     `json:"reference_date"`
	Trigger       string     `json:"trigger"`
	RequestedBy   string     `json:"requested_by"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	CreatedAt     time.Time  `json:"created_at"`
	RunAfter      *time.Time `json:"run_after,omitempty"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	Records       *int       `json:"records,omitempty"`
	Error         string     `json:"error,omitempty"`
}

type jobView struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	LastRun     *jobRunView `json:"last_run,omitempty"`
}

func viewRun(r jobs.Run) jobRunView {
	view := jobRunView{
		ID: r.ID, URI: r.URI(), Job: string(r.Job), ReferenceDate: formatDate(r.ReferenceDate), Trigger: string(r.Trigger),
		RequestedBy: r.RequestedBy, Status: string(r.Status), Attempts: r.Attempts, CreatedAt: r.CreatedAt,
		StartedAt: r.StartedAt, FinishedAt: r.FinishedAt, Records: r.Records, Error: r.Error,
	}
	if r.Status == jobs.Waiting {
		view.RunAfter = &r.RunAfter
	}
	return view
}

func (d Admin) listJobs(c *gin.Context) {
	found, err := d.Jobs.Jobs(c.Request.Context())
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list[jobView]{Items: mapped(found, func(s appjobs.JobState) jobView {
		view := jobView{Name: string(s.Name), Description: s.Description}
		if s.LastRun != nil {
			view.LastRun = new(viewRun(*s.LastRun))
		}
		return view
	})})
}

func (d Admin) listJobRuns(c *gin.Context) {
	limit, ok := pageSize(c)
	if !ok {
		return
	}
	var before uuid.NullUUID
	if cursor := c.Query("cursor"); cursor != "" {
		id, err := uuid.Parse(cursor)
		if err != nil {
			invalidParameter(c, "cursor")
			return
		}
		before = uuid.NullUUID{UUID: id, Valid: true}
	}
	found, err := d.Jobs.Runs(c.Request.Context(), jobs.Name(c.Param("job")), before, limit+1)
	if err != nil {
		d.fail(c, err)
		return
	}
	var next string
	if len(found) > limit { // the extra run shows that another page follows
		found = found[:limit]
		next = found[limit-1].ID.String()
	}
	c.JSON(http.StatusOK, list[jobRunView]{Items: mapped(found, viewRun), NextCursor: next})
}

func (d Admin) requestJobRun(c *gin.Context) {
	var body jobRunRequest
	if !decode(c, &body) {
		return
	}
	input := appjobs.RequestRunInput{Job: jobs.Name(c.Param("job")), Origin: originOf(c)}
	if body.Date != "" {
		input.Date, _ = time.Parse(time.DateOnly, body.Date) // decode has checked it
	}
	id, err := d.RequestRun.Execute(c.Request.Context(), input)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, jobRunRequested{ID: id})
}

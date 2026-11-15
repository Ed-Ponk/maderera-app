package healthdomain

type Status string

const (
	StatusOk       Status = "ok"
	StatusDegraded Status = "degraded"
	StatusError    Status = "error"
)

type SystemHealth struct {
	Status   Status
	Database Status
}

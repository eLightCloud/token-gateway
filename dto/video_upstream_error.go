package dto

// VideoUpstreamError keeps provider diagnostics available to the error logger.
// Only PublicMessage may be returned to the caller.
type VideoUpstreamError struct {
	HTTPStatus    int    `json:"-"`
	Diagnostic    string `json:"-"`
	PublicMessage string `json:"-"`
}

func (e *VideoUpstreamError) Error() string { return e.Diagnostic }

func (e *TaskError) IsVideoUpstreamError() bool {
	if e == nil {
		return false
	}
	_, ok := e.Error.(*VideoUpstreamError)
	return ok
}

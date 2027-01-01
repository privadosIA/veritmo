package folders

import "net/http"

// Busy is something that has to end before a folder is changed.
type Busy struct {
	Kind    string `json:"kind"` // run, download, generation, job
	ID      string `json:"id,omitempty"`
	Project string `json:"project,omitempty"`
}

// Refusal is a request that was understood and is not done: what the answer says and with which status.
type Refusal struct {
	Status   int       `json:"-"`
	Code     string    `json:"-"` // the API's error code (conflict, validation_failed, ...)
	Reason   string    `json:"-"` // busy, locked, job_running, folders_busy, not_verified, shared, references, in_use
	Message  string    `json:"-"`
	Problems []Problem `json:"problems,omitempty"`
	Warnings []Problem `json:"warnings,omitempty"`
	Busy     []Busy    `json:"busy,omitempty"`
}

func (r *Refusal) Error() string { return r.Message }

func conflict(reason, msg string, busy ...Busy) *Refusal {
	return &Refusal{Status: http.StatusConflict, Code: "conflict", Reason: reason, Message: msg, Busy: busy}
}

func invalid(msg string, problems, warnings []Problem) *Refusal {
	return &Refusal{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Message: msg, Problems: problems, Warnings: warnings}
}

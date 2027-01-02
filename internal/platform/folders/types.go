// Package folders is where the person chooses the folder of the models and the folder of the projects, and changes them (spec folder-choice): the
// choice kept next to the database, the order in which it wins over flags and variables, the check of a new folder, the copy that moves what is kept
// to it, the links made again at every start and the deletion of the folder that was left.
//
// What is in a folder (its mark, whether it is there, the space, whether it is a network folder) is the package media's; this one decides which folder
// that is and how it is changed.
package folders

import "time"

// Role is which of the two folders.
type Role string

// The two folders. Media is the one the person calls "projects": what Veritmo makes.
const (
	Models Role = "models"
	Media  Role = "media"
)

// Valid says whether r is one of the two.
func (r Role) Valid() bool { return r == Models || r == Media }

// Source is where a folder comes from.
type Source string

// The places a folder comes from, from the one that wins.
const (
	FromChoice   Source = "choice"
	FromFlag     Source = "flag"
	FromEnv      Source = "env"
	FromUserFile Source = "user-file"
	FromInstall  Source = "install"
	FromDefault  Source = "default"
)

// Layout is how the projects are kept (Media only).
type Layout string

// The ways the projects are kept: inside the install, in a media folder with links into it, or the projects folder moved whole where links cannot be made.
const (
	LayoutInside Layout = "inside"
	LayoutLinks  Layout = "links"
	LayoutWhole  Layout = "whole"
)

// Mode is how a folder is changed.
type Mode string

// UseThere keeps what is in the new folder; Copy copies what the current folder holds.
const (
	UseThere Mode = "use"
	Copy     Mode = "copy"
)

// Codes of the problems and warnings of a check (the contract's FolderProblem).
const (
	CodeNotAbsolute      = "not_absolute"
	CodeRoot             = "root"
	CodeSystem           = "system"
	CodeNested           = "nested"
	CodeProgram          = "program"
	CodeNotWritable      = "not_writable"
	CodeNoRoom           = "no_room"
	CodeNotMounted       = "not_mounted"
	CodeNoLinks          = "no_links"
	CodeNotFound         = "not_found"
	CodeNotAFolder       = "not_a_folder"
	CodeSame             = "same"
	CodeInUseBy          = "in_use_by_other"
	CodeForeign          = "foreign_files"
	CodeMissingProj      = "missing_projects"
	CodeCreatedSince     = "created_since"
	CodeLinkNote         = "link_note" // the start did not link or set aside a folder: Message says which and why
	CodeOldStays         = "old_stays" // the last change of this same folder left an old folder that this one makes Veritmo forget: it stays where it is, to be deleted by hand
	CodeReferences       = "references"
	CodeNotVisible       = "not_visible_in_container" // a problem: the container does not see the folder at all
	CodeContainerDisk    = "container_disk"           // a warning: the folder is there, on the container's own disk, and goes with the container if it is deleted
	CodeNoAnswer         = "no_answer"
	CodeConflicts        = "conflicting_files"
	CodeNotCopied        = "not_copied"
	CodeChoiceUnreadable = "choice_unreadable"
	CodeUnreadable       = "unreadable"
)

// Problem is a refusal or a warning of the check of a folder.
type Problem struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Detail  *Detail `json:"detail,omitempty"`
}

// Detail is what a code has to say besides its message.
type Detail struct {
	NeededBytes int64    `json:"needed_bytes,omitempty"`
	FreeBytes   int64    `json:"free_bytes,omitempty"`
	Other       string   `json:"other,omitempty"`
	Count       int      `json:"count,omitempty"`
	Examples    []string `json:"examples,omitempty"`
	// Command is what has to be pasted in a terminal and nothing else (never an explanation), with what the server does not know between <>: in a container,
	// for not_visible_in_container, the line that puts the folder in it. Container, RunOn, MountAt, Change and FillIn say the same thing in parts, so that a screen words
	// it in its own language outside the box: Container is the kind of container (lxc, docker), RunOn where the command is run (host: the machine that holds the
	// container; inside), MountAt where the server will see the folder inside the container, Change what has to be changed (mount_point: a mount point of the
	// container, lxc; bind_mount: a bind mount of the service, docker; mount_disk: the disk of the folder is not mounted) and FillIn the names of the <markers> of
	// Command that the person replaces. Path is a file or a folder that the problem is about when that is not a command (choice_unreadable: the file of the choice).
	Command   string   `json:"command,omitempty"`
	Container string   `json:"container,omitempty"`
	RunOn     string   `json:"run_on,omitempty"`
	Path      string   `json:"path,omitempty"`
	MountAt   string   `json:"mount_at,omitempty"`
	Change    string   `json:"change,omitempty"`
	FillIn    []string `json:"fill_in,omitempty"`
	// Role, Bytes and Files describe the folder a warning is about when it is not the one that is being checked (old_stays: the old folder of that role).
	Role Role `json:"role,omitempty"`
	// Reason, Folder, Target, Current and FirstMissing are what a link_note says in parts, for a screen to word in its own language: Reason is not_whole,
	// real_folder, leads_elsewhere or error; Folder the folder of the install that stays, Target where its link would lead, Current where it leads now
	// (leads_elsewhere) and FirstMissing the first file it has that Target does not.
	Reason       string `json:"reason,omitempty"`
	Folder       string `json:"folder,omitempty"`
	Target       string `json:"target,omitempty"`
	Current      string `json:"current,omitempty"`
	FirstMissing string `json:"first_missing,omitempty"`
	Bytes        int64  `json:"bytes,omitempty"`
	Files        int    `json:"files,omitempty"`
}

// Verdict is the answer of the check of a folder.
type Verdict struct {
	OK       bool      `json:"ok"`
	Dir      string    `json:"dir"`
	Problems []Problem `json:"problems"`
	Warnings []Problem `json:"warnings"`
	// NeededBytes is what still has to be written (the room the folder must have); TotalBytes is all the copy would hold and AlreadyBytes what is in the
	// folder already, equal to its source: a copy that was cut, or a folder filled by hand, does not ask for the room twice.
	NeededBytes  int64  `json:"needed_bytes,omitempty"`
	TotalBytes   int64  `json:"total_bytes,omitempty"`
	AlreadyBytes int64  `json:"already_bytes,omitempty"`
	FreeBytes    int64  `json:"free_bytes,omitempty"`
	SameDisk     bool   `json:"same_disk,omitempty"`
	Network      bool   `json:"network,omitempty"`
	Layout       Layout `json:"layout,omitempty"`
	VerifySecs   int    `json:"verify_seconds,omitempty"`
	Container    string `json:"container,omitempty"`
}

// User is an install that uses a folder.
type User struct {
	Host       string    `json:"host"`
	InstallDir string    `json:"install_dir"`
	LastSeen   time.Time `json:"last_seen"`
}

// OldFolder is what the last change left behind.
type OldFolder struct {
	Dir        string   `json:"dir"`
	Bytes      int64    `json:"bytes"`
	Files      int      `json:"files,omitempty"`
	Verified   bool     `json:"verified"`
	CanDelete  bool     `json:"can_delete"`
	Blockers   []string `json:"blockers,omitempty"`
	References int      `json:"references,omitempty"`
	SharedBy   []User   `json:"shared_by,omitempty"`
	// Removal is the deletion of this folder while it goes on (it reads what it deletes to be sure that the copy is whole, which takes as long as reading it).
	Removal *Removal `json:"removal,omitempty"`
}

// RemovalState is where the deletion of the old folder is.
type RemovalState string

// The states of a deletion of the old folder. A cut or interrupted one is gone on by asking again.
const (
	RemovalRunning     RemovalState = "running"
	RemovalDone        RemovalState = "done"
	RemovalFailed      RemovalState = "failed"
	RemovalCancelled   RemovalState = "cancelled"
	RemovalInterrupted RemovalState = "interrupted"
)

// Removal is the deletion of the old folder: a job in the background, like the copy. It reads what it deletes (a model is compared with its copy by content),
// so it takes as long as reading it, and it does not depend on who asked for it: closing the page or the console does not stop it.
type Removal struct {
	Role         Role         `json:"role"`
	State        RemovalState `json:"state"`
	Phase        string       `json:"phase,omitempty"` // checking, deleting
	FilesTotal   int          `json:"files_total"`
	FilesDone    int          `json:"files_done"`
	BytesTotal   int64        `json:"bytes_total"`
	BytesDone    int64        `json:"bytes_done"`
	Current      string       `json:"current_file,omitempty"`
	RemovedFiles int          `json:"removed_files"`
	RemovedBytes int64        `json:"removed_bytes"`
	// Left is what stayed in the old folder and why (up to 20 names), and LeftMore how many more.
	Left      []string  `json:"left"`
	LeftMore  int       `json:"left_more,omitempty"`
	CanResume bool      `json:"can_resume"`
	Error     *JobError `json:"error,omitempty"`
	StartedAt time.Time `json:"started_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Folder is one of the two folders as the server has it now.
type Folder struct {
	Role        Role       `json:"role"`
	Dir         string     `json:"dir"`
	Source      Source     `json:"source"`
	Locked      bool       `json:"locked"`
	LockedBy    string     `json:"locked_by,omitempty"`
	Layout      Layout     `json:"layout,omitempty"`
	Available   bool       `json:"available"`
	Problem     string     `json:"problem,omitempty"`
	ProblemCode string     `json:"problem_code,omitempty"`
	Network     bool       `json:"network,omitempty"`
	FreeBytes   uint64     `json:"free_bytes,omitempty"`
	TotalBytes  uint64     `json:"total_bytes,omitempty"`
	UsedBytes   int64      `json:"used_bytes,omitempty"`
	SharedBy    []User     `json:"shared_by,omitempty"`
	Previous    string     `json:"previous,omitempty"`
	Old         *OldFolder `json:"old_folder,omitempty"`
}

// Restart says whether the server has to be restarted for a change to apply, and how.
type Restart struct {
	Pending bool   `json:"pending"`
	How     string `json:"how"` // none, automatic, manual
	Text    *Text  `json:"text,omitempty"`
	Command string `json:"command,omitempty"`
}

// Text is a sentence in the two languages of the product.
type Text struct {
	ES string `json:"es"`
	EN string `json:"en"`
}

// State is where a change is.
type State string

// The states of a change.
const (
	StateChecking       State = "checking"
	StateWaiting        State = "waiting"
	StateCopying        State = "copying"
	StateVerifying      State = "verifying"
	StateSwitching      State = "switching"
	StateRestartPending State = "restart-pending"
	StateDone           State = "done"
	StateFailed         State = "failed"
	StateCancelled      State = "cancelled"
	StateInterrupted    State = "interrupted"
)

// Reference is an absolute path into the old folder that was found.
type Reference struct {
	Where   string `json:"where"`
	Count   int    `json:"count"`
	Example string `json:"example,omitempty"`
}

// JobError is why a change failed.
type JobError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Job is a change of a folder.
type Job struct {
	ID            string      `json:"id"`
	Role          Role        `json:"role"`
	From          string      `json:"from"`
	To            string      `json:"to"`
	Mode          Mode        `json:"mode"`
	State         State       `json:"state"`
	FilesTotal    int         `json:"files_total,omitempty"`
	FilesDone     int         `json:"files_done,omitempty"`
	BytesTotal    int64       `json:"bytes_total,omitempty"`
	BytesDone     int64       `json:"bytes_done,omitempty"`
	Rate          int64       `json:"rate_bytes_per_second,omitempty"`
	ETASeconds    int         `json:"eta_seconds,omitempty"`
	CurrentFile   string      `json:"current_file,omitempty"`
	Verified      bool        `json:"verified"`
	WritesBlocked bool        `json:"writes_blocked,omitempty"`
	CanResume     bool        `json:"can_resume,omitempty"`
	StartedAt     time.Time   `json:"started_at,omitempty"`
	UpdatedAt     time.Time   `json:"updated_at,omitempty"`
	Error         *JobError   `json:"error,omitempty"`
	Missing       []string    `json:"missing_projects,omitempty"`
	References    []Reference `json:"references,omitempty"`
	LeftInOld     []string    `json:"left_in_old,omitempty"`
	Conflicts     []string    `json:"conflicts,omitempty"`
	// NotCopied are the links that lead nowhere, which were accepted to be left: the copy does not have them.
	NotCopied []string `json:"not_copied,omitempty"`
}

// View is what GET /api/folders answers.
type View struct {
	Folders   []Folder `json:"folders"`
	Locked    bool     `json:"locked"`
	LockedBy  string   `json:"locked_by,omitempty"`
	Job       *Job     `json:"job,omitempty"`
	Restart   Restart  `json:"restart"`
	Container string   `json:"container,omitempty"`
	// Removal is the last deletion of an old folder (running, cut, interrupted or done): it stays after the old folder is gone, until the next change.
	Removal *Removal `json:"removal,omitempty"`
	// ChoiceProblem is there while the file of the choice cannot be read: the folders in use are the ones the flags and the variables say, which may not be
	// the ones the person chose, and nothing is written (no runs, no downloads) until the person chooses.
	ChoiceProblem *Problem `json:"choice_problem,omitempty"`
	// Notes are what the links of the last start did not do and the person should know: a folder that stays in the install because what it holds is not all in
	// the new one (so nothing was linked and nothing was set aside). Each is a sentence with the path; they come back at every start while they are true.
	Notes []Problem `json:"notes,omitempty"`
}

// ChangeRequest is what POST /api/folders/change takes.
type ChangeRequest struct {
	Role   Role     `json:"role"`
	Dir    string   `json:"dir"`
	Mode   Mode     `json:"mode"`
	Accept []string `json:"accept,omitempty"`
}

// CheckRequest is what POST /api/folders/check takes.
type CheckRequest struct {
	Role Role   `json:"role"`
	Dir  string `json:"dir"`
	Mode Mode   `json:"mode,omitempty"`
}

// DeleteOldRequest is what DELETE /api/folders/old takes.
type DeleteOldRequest struct {
	Role    Role     `json:"role"`
	Confirm string   `json:"confirm"`
	Accept  []string `json:"accept,omitempty"`
}

// Removed is what deleting the old folder did.
type Removed struct {
	Files    int      `json:"removed_files"`
	Bytes    int64    `json:"removed_bytes"`
	Left     []string `json:"left"`
	LeftMore int      `json:"left_more,omitempty"`
}

// Package share holds the policy rules for the file share plugin.
// The rules have no Filestash imports. Tests in this repository can use them.
package share

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	stdpath "path"
	"strings"
	"time"
)

// idByteCount is the number of random bytes in a link id.
const idByteCount = 16

// ModeMarkerKey is the JSON member that holds the plugin mode marker.
const ModeMarkerKey = "plg_share_mode"

// Errors returned by the share policy.
var (
	// ErrReadDenied states that the link denies read access.
	ErrReadDenied = errors.New("link denies read access")
	// ErrWriteDenied states that the link denies write access.
	ErrWriteDenied = errors.New("link denies write access")
	// ErrOperationUnknown states that the operation has no policy rule.
	ErrOperationUnknown = errors.New("operation is unknown")
	// ErrModeUnknown states that a submitted mode has no definition.
	ErrModeUnknown = errors.New("mode must be view or edit")
	// ErrPathOutside states that a path is outside the share root.
	ErrPathOutside = errors.New("path is outside the share root")
	// ErrWeakLinkID states that a link id has too few random bits.
	ErrWeakLinkID = errors.New("link id must use 128 random bits")
	// ErrLinkIDSupplied states that a caller set a link id in the request body.
	ErrLinkIDSupplied = errors.New("caller must not set the link id")
)

// RouteError holds an HTTP status and a message.
type RouteError struct {
	Code int
	Text string
}

// Error returns the message of a route error.
func (e RouteError) Error() string {
	return e.Text
}

// Status returns the HTTP status of a route error.
func (e RouteError) Status() int {
	return e.Code
}

// ErrLinkExpired reports an expired share link.
var ErrLinkExpired = RouteError{Code: 410, Text: "share link has expired"}

// ProofRouteError returns the error that the plugin sends for a proof request.
func ProofRouteError() RouteError {
	return RouteError{Code: 404, Text: "proof route is not available"}
}

// Mode names the access level of a share link.
type Mode string

// Modes that the plugin stores with the core share flags.
const (
	ModeView          Mode = "view"
	ModeEditFile      Mode = "edit_file"
	ModeEditDirectory Mode = "edit_directory"
)

// Operation names a file operation that a share may allow or deny.
type Operation string

// Operations that the authorisation middleware checks.
const (
	OpLs    Operation = "ls"
	OpCat   Operation = "cat"
	OpStat  Operation = "stat"
	OpMkdir Operation = "mkdir"
	OpRm    Operation = "rm"
	OpMv    Operation = "mv"
	OpSave  Operation = "save"
	OpTouch Operation = "touch"
)

// Link holds the stored fields of a share link.
type Link struct {
	Mode      string
	Password  *string
	Users     *string
	Expire    *int64
	CanRead   bool
	CanWrite  bool
	CanUpload bool
}

// Flags returns the core share flags of a mode.
// View gives read access only.
// Edit on a file gives read and write access.
// Edit on a directory gives read, write, and upload access.
func (m Mode) Flags() (canRead bool, canWrite bool, canUpload bool) {
	switch m {
	case ModeView:
		return true, false, false
	case ModeEditFile:
		return true, true, false
	case ModeEditDirectory:
		return true, true, true
	default:
		return false, false, false
	}
}

// Allows returns nil when a mode permits an operation.
// Read operations need read access. Write operations need write access.
func (m Mode) Allows(op Operation) error {
	canRead, canWrite, _ := m.Flags()
	switch op {
	case OpLs, OpCat, OpStat:
		if canRead {
			return nil
		}
		return ErrReadDenied
	case OpMkdir, OpRm, OpMv, OpSave, OpTouch:
		if canWrite {
			return nil
		}
		return ErrWriteDenied
	default:
		return ErrOperationUnknown
	}
}

// BlocksWebdavMethod reports whether a mode blocks a WebDAV method.
// Edit on a file blocks every method that changes the file tree.
// The client changes file content with POST on /api/files/cat.
func (m Mode) BlocksWebdavMethod(method string) bool {
	if m != ModeEditFile {
		return false
	}
	switch method {
	case "DELETE", "MOVE", "COPY", "MKCOL", "PUT", "LOCK", "UNLOCK":
		return true
	default:
		return false
	}
}

// BlocksFileChange reports whether a mode blocks a file change endpoint.
// Edit on a file blocks the remove and move endpoints.
func (m Mode) BlocksFileChange(path string) bool {
	if m != ModeEditFile {
		return false
	}
	return strings.HasSuffix(path, "/api/files/rm") || strings.HasSuffix(path, "/api/files/mv")
}

// NewLinkID returns a link id with 128 bits from crypto/rand.
// The value has 22 base64url characters.
func NewLinkID() (string, error) {
	value := make([]byte, idByteCount)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

// ValidateLinkID accepts a link id with 128 random bits.
// It rejects a short slug and a custom slug.
func ValidateLinkID(id string) error {
	if len(id) != base64.RawURLEncoding.EncodedLen(idByteCount) {
		return ErrWeakLinkID
	}
	value, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil || len(value) != idByteCount {
		return ErrWeakLinkID
	}
	return nil
}

// ParseMode returns the mode for a submitted value and a path type.
// An empty value gives view mode. An edit value on a file gives file mode.
func ParseMode(value string, isDirectory bool) (Mode, error) {
	switch value {
	case "", "view":
		return ModeView, nil
	case "edit":
		if isDirectory {
			return ModeEditDirectory, nil
		}
		return ModeEditFile, nil
	default:
		return ModeView, ErrModeUnknown
	}
}

// PathWithin reports whether a path stays inside the share root.
// A relative path stays inside because the backend root is the share path.
// A relative path with ".." stays outside.
func PathWithin(root string, path string) bool {
	cleanRoot := stdpath.Clean(root)
	if cleanRoot == "." {
		cleanRoot = "/"
	}
	cleanPath := stdpath.Clean(path)
	if stdpath.IsAbs(path) {
		if cleanPath == "/" || cleanPath == cleanRoot {
			return true
		}
		return strings.HasPrefix(cleanPath, strings.TrimSuffix(cleanRoot, "/")+"/")
	}
	return cleanPath != ".." && !strings.HasPrefix(cleanPath, "../")
}

// ModeFromFlags derives a mode from stored core flags.
func ModeFromFlags(canRead bool, canWrite bool, canUpload bool) Mode {
	if !canRead {
		return ModeView
	}
	if !canWrite {
		return ModeView
	}
	if canUpload {
		return ModeEditDirectory
	}
	return ModeEditFile
}

// Normalize returns the mode and the expire value of a stored link.
// It uses the mode from the plugin marker. A link without a valid marker
// gets view mode. It ignores a password and a users value.
// The expire value stays unchanged.
func (l Link) Normalize() (Mode, *int64) {
	switch Mode(l.Mode) {
	case ModeView, ModeEditFile, ModeEditDirectory:
		return Mode(l.Mode), l.Expire
	default:
		return ModeView, l.Expire
	}
}

// Marker returns the stored value of a mode.
func (m Mode) Marker() string {
	return string(m)
}

// ExpireFromDate parses an expire date and returns Unix milliseconds.
// The value is the end of the selected day in UTC.
// An empty date means that the link has no expire value.
func ExpireFromDate(date string, now time.Time) (*int64, error) {
	if date == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return nil, ErrExpireDate
	}
	millis := parsed.Add(24*time.Hour - time.Millisecond).UnixMilli()
	if now.UnixMilli() > millis {
		return nil, ErrExpirePast
	}
	return &millis, nil
}

// CheckExpiry returns an error when an expire value is before now.
// A nil value means that the link has no expire value.
func CheckExpiry(expire *int64, now time.Time) error {
	if expire == nil || now.UnixMilli() <= *expire {
		return nil
	}
	return ErrLinkExpired
}

// Errors returned while an expire date is parsed.
var (
	// ErrExpireDate states that the expire date has the wrong format.
	ErrExpireDate = errors.New("expire date must use YYYY-MM-DD")
	// ErrExpirePast states that the expire date is in the past.
	ErrExpirePast = errors.New("expire date is in the past")
)

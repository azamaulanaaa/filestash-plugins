package share

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

var policyNow = time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)

func stringPtr(value string) *string {
	return &value
}

func int64Ptr(value int64) *int64 {
	return &value
}

func TestNewLinkIDUsesSixteenRandomBytes(t *testing.T) {
	id, err := NewLinkID()
	if err != nil {
		t.Fatalf("NewLinkID returned %v. Want nil.", err)
	}
	if len(id) != 22 {
		t.Fatalf("NewLinkID returned %d characters. Want 22.", len(id))
	}
	value, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil {
		t.Fatalf("NewLinkID returned invalid base64url: %v", err)
	}
	if len(value) != 16 {
		t.Fatalf("NewLinkID returned %d bytes. Want 16.", len(value))
	}
}

func TestNewLinkIDProducesDistinctValues(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id, err := NewLinkID()
		if err != nil {
			t.Fatalf("NewLinkID returned %v. Want nil.", err)
		}
		if seen[id] {
			t.Fatalf("NewLinkID repeated the id %q.", id)
		}
		seen[id] = true
	}
}

func TestValidateLinkIDAcceptsGeneratedID(t *testing.T) {
	id, err := NewLinkID()
	if err != nil {
		t.Fatalf("NewLinkID returned %v. Want nil.", err)
	}
	if err := ValidateLinkID(id); err != nil {
		t.Fatalf("ValidateLinkID returned %v. Want nil.", err)
	}
}

func TestValidateLinkIDRejectsShortSlug(t *testing.T) {
	for _, id := range []string{"", "docs", "short-slug"} {
		if err := ValidateLinkID(id); !errors.Is(err, ErrWeakLinkID) {
			t.Fatalf("ValidateLinkID(%q) returned %v. Want ErrWeakLinkID.", id, err)
		}
	}
}

func TestValidateLinkIDRejectsCustomSlug(t *testing.T) {
	if err := ValidateLinkID("my-private-link-2026"); !errors.Is(err, ErrWeakLinkID) {
		t.Fatalf("ValidateLinkID returned %v. Want ErrWeakLinkID.", err)
	}
}

func TestValidateLinkIDRejectsInvalidEncoding(t *testing.T) {
	if err := ValidateLinkID("!!!!!!!!!!!!!!!!!!!!!!"); !errors.Is(err, ErrWeakLinkID) {
		t.Fatalf("ValidateLinkID returned %v. Want ErrWeakLinkID.", err)
	}
}

func TestViewModeUsesReadOnlyFlags(t *testing.T) {
	canRead, canWrite, canUpload := ModeView.Flags()
	if !canRead || canWrite || canUpload {
		t.Fatalf("View flags are %t %t %t. Want true false false.", canRead, canWrite, canUpload)
	}
}

func TestEditFileModeAllowsWriteButNotUpload(t *testing.T) {
	canRead, canWrite, canUpload := ModeEditFile.Flags()
	if !canRead || !canWrite || canUpload {
		t.Fatalf("File flags are %t %t %t. Want true true false.", canRead, canWrite, canUpload)
	}
}

func TestEditDirectoryModeAllowsUpload(t *testing.T) {
	canRead, canWrite, canUpload := ModeEditDirectory.Flags()
	if !canRead || !canWrite || !canUpload {
		t.Fatalf("Directory flags are %t %t %t. Want true true true.", canRead, canWrite, canUpload)
	}
}

func TestViewModeDeniesWriteOperations(t *testing.T) {
	for _, op := range []Operation{OpMkdir, OpRm, OpMv, OpSave, OpTouch} {
		if err := ModeView.Allows(op); !errors.Is(err, ErrWriteDenied) {
			t.Fatalf("View mode allows %s. Want ErrWriteDenied.", op)
		}
	}
}

func TestEditFileModeAllowsReadAndWriteOperations(t *testing.T) {
	for _, op := range []Operation{OpLs, OpCat, OpStat, OpMkdir, OpRm, OpMv, OpSave, OpTouch} {
		if err := ModeEditFile.Allows(op); err != nil {
			t.Fatalf("File mode denies %s: %v. Want nil.", op, err)
		}
	}
}

func TestEditFileModeBlocksFileTreeMethods(t *testing.T) {
	for _, method := range []string{"DELETE", "MOVE", "COPY", "MKCOL", "PUT", "LOCK", "UNLOCK"} {
		if !ModeEditFile.BlocksWebdavMethod(method) {
			t.Fatalf("File mode allows %s. Want a blocked method.", method)
		}
	}
}

func TestEditFileModeAllowsReadOnlyMethods(t *testing.T) {
	for _, method := range []string{"GET", "HEAD", "OPTIONS", "PROPFIND"} {
		if ModeEditFile.BlocksWebdavMethod(method) {
			t.Fatalf("File mode blocks %s. Want an allowed method.", method)
		}
	}
}

func TestEditFileModeBlocksRemoveAndMoveEndpoints(t *testing.T) {
	for _, path := range []string{"/api/files/rm", "/base/api/files/mv"} {
		if !ModeEditFile.BlocksFileChange(path) {
			t.Fatalf("File mode allows %s. Want a blocked endpoint.", path)
		}
	}
	if ModeEditFile.BlocksFileChange("/api/files/cat") {
		t.Fatal("File mode blocks the content write endpoint. Want an allowed endpoint.")
	}
}

func TestEditDirectoryModeAllowsWebdavMethods(t *testing.T) {
	for _, method := range []string{"DELETE", "MOVE", "PUT", "MKCOL"} {
		if ModeEditDirectory.BlocksWebdavMethod(method) {
			t.Fatalf("Directory mode blocks %s. Want an allowed method.", method)
		}
	}
}

func TestModeFromFlagsMapsViewMode(t *testing.T) {
	if got := ModeFromFlags(true, false, false); got != ModeView {
		t.Fatalf("ModeFromFlags returned %q. Want view.", got)
	}
}

func TestModeFromFlagsMapsEditModes(t *testing.T) {
	if got := ModeFromFlags(true, true, false); got != ModeEditFile {
		t.Fatalf("ModeFromFlags returned %q. Want edit_file.", got)
	}
	if got := ModeFromFlags(true, true, true); got != ModeEditDirectory {
		t.Fatalf("ModeFromFlags returned %q. Want edit_directory.", got)
	}
}

func TestNormalizeIgnoresLegacyPasswordValue(t *testing.T) {
	link := Link{
		Password:  stringPtr("old-hash"),
		CanRead:   true,
		CanWrite:  true,
		CanUpload: true,
	}
	mode, _ := link.Normalize()
	if mode != ModeView {
		t.Fatalf("Normalize returned mode %q. Want view.", mode)
	}
}

func TestNormalizeIgnoresLegacyUsersValue(t *testing.T) {
	link := Link{
		Users:     stringPtr("user@example.com"),
		CanRead:   true,
		CanWrite:  true,
		CanUpload: true,
	}
	mode, _ := link.Normalize()
	if mode != ModeView {
		t.Fatalf("Normalize returned mode %q. Want view.", mode)
	}
}

func TestNormalizeIgnoresStoredFlagsWithoutMarker(t *testing.T) {
	link := Link{
		CanRead:   true,
		CanWrite:  true,
		CanUpload: true,
	}
	mode, _ := link.Normalize()
	if mode != ModeView {
		t.Fatalf("Normalize returned mode %q. Want view for a link without a marker.", mode)
	}
}

func TestNormalizeUsesStoredModeMarker(t *testing.T) {
	tests := []struct {
		marker string
		want   Mode
	}{
		{marker: ModeView.Marker(), want: ModeView},
		{marker: ModeEditFile.Marker(), want: ModeEditFile},
		{marker: ModeEditDirectory.Marker(), want: ModeEditDirectory},
	}
	for _, tc := range tests {
		link := Link{Mode: tc.marker, CanRead: false, CanWrite: false, CanUpload: false}
		got, _ := link.Normalize()
		if got != tc.want {
			t.Fatalf("Normalize returned mode %q. Want %q.", got, tc.want)
		}
	}
}

func TestNormalizeRejectsUnknownModeMarker(t *testing.T) {
	link := Link{Mode: "admin", CanRead: true, CanWrite: true, CanUpload: true}
	mode, _ := link.Normalize()
	if mode != ModeView {
		t.Fatalf("Normalize returned mode %q. Want view for an unknown marker.", mode)
	}
}

func TestNormalizeKeepsExpireWithModeMarker(t *testing.T) {
	expire := policyNow.Add(time.Hour).UnixMilli()
	link := Link{Mode: ModeEditFile.Marker(), Expire: &expire}
	mode, gotExpire := link.Normalize()
	if mode != ModeEditFile {
		t.Fatalf("Normalize returned mode %q. Want edit_file.", mode)
	}
	if gotExpire == nil || *gotExpire != expire {
		t.Fatal("Normalize dropped the expire value. Want the original value.")
	}
}

func TestModeMarkerKeyNamesJSONMember(t *testing.T) {
	if ModeMarkerKey != "plg_share_mode" {
		t.Fatalf("ModeMarkerKey is %q. Want plg_share_mode.", ModeMarkerKey)
	}
}

func TestNormalizeHonorsLegacyExpireValue(t *testing.T) {
	expire := policyNow.Add(-time.Hour).UnixMilli()
	link := Link{Password: stringPtr("old-hash"), Expire: &expire}
	mode, gotExpire := link.Normalize()
	if mode != ModeView {
		t.Fatalf("Normalize returned mode %q. Want view.", mode)
	}
	if gotExpire == nil || *gotExpire != expire {
		t.Fatal("Normalize dropped the legacy expire value. Want the original value.")
	}
}

func TestExpireFromDateReturnsNilForEmptyDate(t *testing.T) {
	expire, err := ExpireFromDate("", policyNow)
	if err != nil || expire != nil {
		t.Fatalf("ExpireFromDate returned %v and %v. Want nil and nil.", expire, err)
	}
}

func TestExpireFromDateParsesFutureDate(t *testing.T) {
	want := time.Date(2026, 11, 26, 23, 59, 59, 999000000, time.UTC).UnixMilli()
	expire, err := ExpireFromDate("2026-11-26", policyNow)
	if err != nil {
		t.Fatalf("ExpireFromDate returned %v. Want nil.", err)
	}
	if expire == nil || *expire != want {
		t.Fatalf("ExpireFromDate returned %v. Want %d.", expire, want)
	}
}

func TestExpireFromDateAcceptsToday(t *testing.T) {
	now := time.Date(2026, 11, 25, 15, 30, 0, 0, time.UTC)
	want := time.Date(2026, 11, 25, 23, 59, 59, 999000000, time.UTC).UnixMilli()
	expire, err := ExpireFromDate("2026-11-25", now)
	if err != nil {
		t.Fatalf("ExpireFromDate returned %v. Want nil.", err)
	}
	if expire == nil || *expire != want {
		t.Fatalf("ExpireFromDate returned %v. Want %d.", expire, want)
	}
}

func TestExpireFromDateRejectsMalformedDate(t *testing.T) {
	for _, date := range []string{"25-11-2026", "2026/11/26"} {
		if _, err := ExpireFromDate(date, policyNow); !errors.Is(err, ErrExpireDate) {
			t.Fatalf("ExpireFromDate(%q) returned %v. Want ErrExpireDate.", date, err)
		}
	}
}

func TestExpireFromDateRejectsPastDate(t *testing.T) {
	if _, err := ExpireFromDate("2026-11-24", policyNow); !errors.Is(err, ErrExpirePast) {
		t.Fatalf("ExpireFromDate returned %v. Want ErrExpirePast.", err)
	}
}

func TestCheckExpiryAcceptsLinkWithoutExpire(t *testing.T) {
	if err := CheckExpiry(nil, policyNow); err != nil {
		t.Fatalf("CheckExpiry returned %v. Want nil.", err)
	}
}

func TestCheckExpiryRejectsExpiredLink(t *testing.T) {
	past := policyNow.Add(-time.Millisecond).UnixMilli()
	err := CheckExpiry(&past, policyNow)
	if !errors.Is(err, ErrLinkExpired) {
		t.Fatalf("CheckExpiry returned %v. Want ErrLinkExpired.", err)
	}
	if got := RouteErrorStatus(err); got != 410 {
		t.Fatalf("Expired link status is %d. Want 410.", got)
	}
}

func TestCheckExpiryAcceptsFutureExpire(t *testing.T) {
	future := policyNow.Add(time.Hour).UnixMilli()
	if err := CheckExpiry(&future, policyNow); err != nil {
		t.Fatalf("CheckExpiry returned %v. Want nil.", err)
	}
}

func TestProofRouteErrorReturns404(t *testing.T) {
	err := ProofRouteError()
	if err.Status() != 404 {
		t.Fatalf("Proof route status is %d. Want 404.", err.Status())
	}
	if err.Error() == "" {
		t.Fatal("Proof route error has no message. Want a message.")
	}
}

func TestRouteErrorCarriesHTTPStatus(t *testing.T) {
	err := RouteError{Code: 405, Text: "method not allowed"}
	if err.Status() != 405 || err.Error() != "method not allowed" {
		t.Fatalf("RouteError returned %d and %q. Want 405 and method not allowed.", err.Status(), err.Error())
	}
}

func TestParseModeMapsViewAndEditValues(t *testing.T) {
	tests := []struct {
		value       string
		isDirectory bool
		want        Mode
	}{
		{value: "", isDirectory: false, want: ModeView},
		{value: "view", isDirectory: true, want: ModeView},
		{value: "edit", isDirectory: false, want: ModeEditFile},
		{value: "edit", isDirectory: true, want: ModeEditDirectory},
	}
	for _, tc := range tests {
		got, err := ParseMode(tc.value, tc.isDirectory)
		if err != nil {
			t.Fatalf("ParseMode(%q) returned %v. Want nil.", tc.value, err)
		}
		if got != tc.want {
			t.Fatalf("ParseMode(%q) returned %q. Want %q.", tc.value, got, tc.want)
		}
	}
}

func TestParseModeRejectsUnknownMode(t *testing.T) {
	if _, err := ParseMode("admin", false); !errors.Is(err, ErrModeUnknown) {
		t.Fatalf("ParseMode(admin) returned %v. Want ErrModeUnknown.", err)
	}
}

func TestPathWithinAcceptsPathsInsideRoot(t *testing.T) {
	for _, path := range []string{"/shared/doc", "/shared/doc/a.txt", "/", "sub/a.txt"} {
		if !PathWithin("/shared/doc", path) {
			t.Fatalf("PathWithin(%q) returned false. Want true.", path)
		}
	}
}

func TestPathWithinRejectsPathsOutsideRoot(t *testing.T) {
	for _, path := range []string{"/shared/other", "..", "../secret"} {
		if PathWithin("/shared/doc", path) {
			t.Fatalf("PathWithin(%q) returned true. Want false.", path)
		}
	}
}

// RouteErrorStatus returns the HTTP status of an error.
func RouteErrorStatus(err error) int {
	if routed, ok := err.(RouteError); ok {
		return routed.Status()
	}
	return 0
}

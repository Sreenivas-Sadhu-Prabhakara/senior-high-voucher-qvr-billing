package qvr

import "strings"

// A grantee typed two ways — "Dela Cruz, Juan" and "dela cruz juan", or the
// same LRN entered twice — bills the government twice for one pupil, or hides a
// retention problem behind a second clean-looking row. The roster matches names
// and LRNs with case, spaces and punctuation removed, and shows the look-alikes
// beside the beneficiary they affect rather than silently merging or ignoring
// them.

// normKey folds a string for matching: lower case, with every character that is
// not a letter or a digit removed. So "Dela Cruz, Juan" and "delacruzjuan"
// share a key, and "LRN 1234" and "lrn-1234" do too.
func normKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// fullNameKey folds a beneficiary's full name for matching.
func fullNameKey(b Beneficiary) string {
	return normKey(b.LastName + b.FirstName)
}

// LookAlike is one other roster entry that resembles a beneficiary closely
// enough that it may be the same pupil recorded twice.
type LookAlike struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	LRN    string `json:"lrn"`
	Reason string `json:"reason"` // "same LRN" or "same name"
}

// lookAlikesFor finds entries elsewhere in the roster that share this
// beneficiary's folded LRN or folded full name.
func lookAlikesFor(b Beneficiary, all []Beneficiary) []LookAlike {
	var out []LookAlike
	lrn := normKey(b.LRN)
	name := fullNameKey(b)
	for _, other := range all {
		if other.ID == b.ID {
			continue
		}
		reason := ""
		if lrn != "" && normKey(other.LRN) == lrn {
			reason = "same LRN"
		} else if name != "" && fullNameKey(other) == name {
			reason = "same name"
		}
		if reason == "" {
			continue
		}
		out = append(out, LookAlike{
			ID:     other.ID,
			Name:   other.DisplayName(),
			LRN:    other.LRN,
			Reason: reason,
		})
	}
	return out
}

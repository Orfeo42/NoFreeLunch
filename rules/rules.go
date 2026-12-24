//go:build ruleguard

package rules

import "github.com/quasilyte/go-ruleguard/dsl"

func logThenReturnError(m dsl.Matcher) {
	m.Match(
		`$_.ErrorContext($*_); $*_; return $*_, $err`,
		`$_.ErrorContext($*_); $*_; return $err`,
		`$_.Error($*_); $*_; return $*_, $err`,
		`$_.Error($*_); $*_; return $err`,
		`$_.WarnContext($*_); $*_; return $*_, $err`,
		`$_.WarnContext($*_); $*_; return $err`,
		`$_.Warn($*_); $*_; return $*_, $err`,
		`$_.Warn($*_); $*_; return $err`,
		`$_.LogAttrs($*_); $*_; return $*_, $err`,
		`$_.LogAttrs($*_); $*_; return $err`,
		`$_.Log($*_); $*_; return $*_, $err`,
		`$_.Log($*_); $*_; return $err`,
	).
		Where(m["err"].Type.Is("error")).
		Report("error is logged and returned: log it once at the boundary")
}

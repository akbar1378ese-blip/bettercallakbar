package tgbot

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBackupFailureLineTrimsAndEscapes(t *testing.T) {
	got := backupFailureLine(" de-fra-1 ", ` node <offline> & "retry" `)
	want := "de-fra-1: node &lt;offline&gt; &amp; &#34;retry&#34;"
	if got != want {
		t.Fatalf("backupFailureLine() = %q, want %q", got, want)
	}
}

func TestBackupFailureLineTruncatesRunes(t *testing.T) {
	got := backupFailureLine("node", strings.Repeat("ب", 400))
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("backupFailureLine() = %q, want ellipsis suffix", got)
	}
	if utf8.RuneCountInString(got) != backupFailureLineLength+3 {
		t.Fatalf("backupFailureLine() rune length = %d, want %d", utf8.RuneCountInString(got), backupFailureLineLength+3)
	}
}

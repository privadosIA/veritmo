package shotprompt

import "testing"

func TestBlankSubjectIsReadAsNoSubject(t *testing.T) {
	for _, blank := range []string{BlankSubjectES, BlankSubjectEN} {
		p, err := Parse("DURATION: 6 s\nSUBJECT: " + blank + "\nSEQUENCE\n[0–6 s]\n00:01 — A hand.\n")
		if err != nil || !p.SubjectBlank || p.Subject != "" {
			t.Fatalf("%q: %v %+v", blank, err, p)
		}
	}
	p, err := Parse("DURATION: 6 s\nSUBJECT: Un hombre.\nSEQUENCE\n[0–6 s]\n00:01 — A hand.\n")
	if err != nil || p.SubjectBlank || p.Subject == "" {
		t.Errorf("filled in: %v %+v", err, p)
	}
}

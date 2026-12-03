package backupmeta

import "testing"

func TestIsBackupComment(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want bool
	}{
		{ZipComment, true},
		{ZipComment + " ", true},
		{"  " + ZipComment, true},
		{ZipComment + ";extra", true},
		{"", false},
		{"   ", false},
		{"other archive", false},
		{"FontGet backup", false},
	}
	for _, tc := range cases {
		if got := IsBackupComment(tc.in); got != tc.want {
			t.Errorf("IsBackupComment(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

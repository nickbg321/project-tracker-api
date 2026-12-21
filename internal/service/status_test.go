package service

import "testing"

func TestProjectStatus(t *testing.T) {
	for _, tt := range []struct {
		total, unfinished int64
		want              ProjectStatus
	}{
		{0, 0, ProjectPending},
		{3, 3, ProjectPending},
		{3, 1, ProjectPending},
		{3, 0, ProjectCompleted},
	} {
		if got := projectStatus(tt.total, tt.unfinished); got != tt.want {
			t.Errorf("%d tasks, %d unfinished: got %s, want %s", tt.total, tt.unfinished, got, tt.want)
		}
	}
}

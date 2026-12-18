package capture

import "testing"

func TestAllowedAllowAll(t *testing.T) {
	cfg := Config{Enabled: true, AllowAll: true}
	if !Allowed("/any/project/at/all", cfg) {
		t.Error("AllowAll should allow any project")
	}
	if !Allowed("C:\\Users\\bojan\\random\\dir", cfg) {
		t.Error("AllowAll should allow Windows paths too")
	}
}

func TestAllowedAllowAllRespectsExclude(t *testing.T) {
	cfg := Config{Enabled: true, AllowAll: true, Exclude: []string{"secret"}}
	if Allowed("/home/user/secret/project", cfg) {
		t.Error("Exclude should veto even with AllowAll")
	}
	if !Allowed("/home/user/public/project", cfg) {
		t.Error("AllowAll should allow non-excluded projects")
	}
}

func TestAllowedEmptyListStillInert(t *testing.T) {
	cfg := Config{Enabled: true} // no Allow, no AllowAll
	if Allowed("/any/project", cfg) {
		t.Error("empty allow list without AllowAll must stay inert")
	}
}

func TestAllowedListStillWorks(t *testing.T) {
	cfg := Config{Enabled: true, Allow: []string{"/home/user/code"}}
	if !Allowed("/home/user/code/project", cfg) {
		t.Error("allow list should still match under its root")
	}
	if Allowed("/home/user/other/project", cfg) {
		t.Error("allow list should not match outside its root")
	}
}

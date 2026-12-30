package firewall

import (
	"reflect"
	"testing"
)

const exe = `C:\Users\Someone\AppData\Local\Programs\MixYun\MixYun.exe`

// on is the policy of a computer on a private network, the firewall on
// for every kind, asking about the programs it blocks.
func on(rules ...Rule) policy {
	return policy{current: ProfilePrivate, of: map[int32]settings{
		ProfileDomain: {on: true}, ProfilePrivate: {on: true}, ProfilePublic: {on: true}}, rules: rules}
}

// in is an inbound rule of MixYun, on.
func in(name string, allow bool, profiles int32) Rule {
	return Rule{Name: name, Program: exe, Inbound: true, Enabled: true, Allow: allow, Profiles: profiles}
}

// TestJudge tells what the firewall does to MixYun: off, allowed,
// blocked as by Cancel, not known yet, on a public network, shielded and
// managed; rules of other programs, of other networks, off or outbound
// don't count.
func TestJudge(t *testing.T) {
	quiet := on()
	quiet.of[ProfilePrivate] = settings{on: true, quiet: true}
	shielded := on(in("MixYun", true, ProfilePrivate))
	shielded.of[ProfilePrivate] = settings{on: true, blockAll: true}
	public := on(in("MixYun", true, ProfilePrivate))
	public.current = ProfilePublic
	both := on(in("MixYun", true, ProfilePrivate))
	both.current = ProfilePrivate | ProfilePublic
	off := on()
	off.of[ProfilePrivate] = settings{}
	managed := on()
	managed.managed = true
	other, outbound, disabled := in("Other", true, ProfilePrivate), in("MixYun", true, ProfilePrivate), in("MixYun", true, ProfilePrivate)
	other.Program = `C:\Other\other.exe`
	outbound.Inbound = false
	disabled.Enabled = false
	for _, tc := range []struct {
		name             string
		p                policy
		want             State
		letsIn, canAllow bool
	}{
		{"off", off, State{Asks: true}, true, false},
		{"allowed", on(in("MixYun", true, ProfilePrivate)), State{On: true, Allowed: true, Asks: true}, true, false},
		{"allowed everywhere", on(in("MixYun", true, 0x7fffffff)), State{On: true, Allowed: true, Asks: true}, true, false},
		{"cancelled", on(in("MixYun", false, ProfilePrivate), in("MixYun", false, ProfilePrivate)), State{On: true, Blocked: true, Asks: true}, false, true},
		{"block wins", on(in("MixYun", true, ProfilePrivate), in("Block", false, ProfilePrivate)), State{On: true, Allowed: true, Blocked: true, Asks: true}, false, true},
		{"not known", on(), State{On: true, Asks: true}, false, true},
		{"quiet", quiet, State{On: true}, false, true},
		{"public", public, State{On: true, Public: true, Asks: true}, false, false},
		{"private and public", both, State{On: true, Allowed: true, Asks: true}, true, false},
		{"shielded", shielded, State{On: true, Allowed: true, Shielded: true, Asks: true}, false, false},
		{"managed", managed, State{On: true, Managed: true, Asks: true}, false, false},
		{"another network's", on(in("MixYun", true, ProfilePublic)), State{On: true, Asks: true}, false, true},
		{"another program's", on(other), State{On: true, Asks: true}, false, true},
		{"outbound", on(outbound), State{On: true, Asks: true}, false, true},
		{"off rule", on(disabled), State{On: true, Asks: true}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := judge(tc.p, exe)
			if got != tc.want || got.LetsIn() != tc.letsIn || got.CanAllow() != tc.canAllow {
				t.Errorf("judge = %+v (lets in %v, can allow %v), want %+v (%v, %v)", got, got.LetsIn(), got.CanAllow(), tc.want, tc.letsIn, tc.canAllow)
			}
		})
	}
}

// TestPlan lets MixYun in: Cancel's rules go off, a rule that blocks it
// on public networks too keeps those, MixYun's own rule comes back on
// and covers private and domain networks, and a rule is added only when
// MixYun has none. Other programs' rules and outbound ones stay.
func TestPlan(t *testing.T) {
	other, outbound := in("Other", false, ProfilePrivate), in("MixYun", false, ProfilePrivate)
	other.Program = `C:\Other\other.exe`
	outbound.Inbound = false
	own := in(RuleName, true, ProfilePublic)
	own.Enabled = false
	for _, tc := range []struct {
		name    string
		rules   []Rule
		changes []change
		add     bool
	}{
		{"none", nil, nil, true},
		{"cancelled", []Rule{in("MixYun", false, ProfilePrivate), in("MixYun", false, ProfilePrivate)},
			[]change{{0, ProfilePrivate, false}, {1, ProfilePrivate, false}}, true},
		{"blocked everywhere", []Rule{in("MixYun", false, 0x7fffffff)}, []change{{0, 0x7fffffff &^ trusted, true}}, true},
		{"blocked on public", []Rule{in("MixYun", false, ProfilePublic)}, nil, true},
		{"own rule", []Rule{own}, []change{{0, ProfilePublic | trusted, true}}, false},
		{"someone else's allow", []Rule{in("Allowed by hand", true, ProfilePublic)}, nil, true},
		{"others", []Rule{other, outbound}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changes, add := plan(tc.rules, exe)
			if !reflect.DeepEqual(changes, tc.changes) || add != tc.add {
				t.Errorf("plan = %+v, add %v; want %+v, %v", changes, add, tc.changes, tc.add)
			}
		})
	}
}

// TestSameProgram matches a rule's program to MixYun's whatever its
// case and slashes, and with Windows' variables, as %LOCALAPPDATA%.
func TestSameProgram(t *testing.T) {
	t.Setenv("MIXYUN_TEST_APPS", `C:\Users\Someone\AppData\Local`)
	for _, tc := range []struct {
		rule string
		same bool
	}{
		{exe, true},
		{`c:\users\someone\appdata\local\programs\mixyun\mixyun.exe`, true},
		{`C:/Users/Someone/AppData/Local/Programs/MixYun/MixYun.exe`, true},
		{`%MIXYUN_TEST_APPS%\Programs\MixYun\MixYun.exe`, true},
		{`%MIXYUN_TEST_UNSET%\Programs\MixYun\MixYun.exe`, false},
		{`C:\Program Files\MixYun\MixYun.exe`, false},
		{"", false},
	} {
		if got := SameProgram(tc.rule, exe); got != tc.same {
			t.Errorf("SameProgram(%q) = %v", tc.rule, got)
		}
	}
	if got := expand(`50%% %MIXYUN_TEST_UNSET% %MIXYUN_TEST_APPS%`); got != `50%% %MIXYUN_TEST_UNSET% C:\Users\Someone\AppData\Local` {
		t.Errorf("expand = %q", got)
	}
}

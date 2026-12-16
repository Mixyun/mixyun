package match

// Reading what a title says about the recording it holds: the song itself,
// a remaster, a live take, a cover, an instrumental, a remix, an acoustic
// take, a sped-up take, a mashup or a short edit. A title naming another
// recording on one side of a pair alone must not be played in place of the
// other; two masters the titles cannot tell apart stay uncertain.

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// VersionKind classifies the recording a title names.
type VersionKind string

const (
	VersionOriginal     VersionKind = "original"
	VersionRemaster     VersionKind = "remaster"
	VersionLive         VersionKind = "live"
	VersionCover        VersionKind = "cover"
	VersionInstrumental VersionKind = "instrumental"
	VersionRemix        VersionKind = "remix"
	VersionAcoustic     VersionKind = "acoustic"
	VersionSped         VersionKind = "sped"
	VersionMashup       VersionKind = "mashup"
	VersionEdit         VersionKind = "edit"
	VersionDJ           VersionKind = "dj"
)

// Verdict is what a pair of titles says of the recordings they hold.
type Verdict int

const (
	// VerdictDifferent means the titles name two recordings: one is a live
	// take, an instrumental, a remix or another version of the other.
	VerdictDifferent Verdict = iota
	// VerdictUncertain means the metadata cannot tell whether the two
	// recordings are one: two masters named differently, or one remix named
	// and the other not.
	VerdictUncertain
	// VerdictSame means nothing in the titles contradicts one recording;
	// the score decides the rest.
	VerdictSame
)

// String names a verdict as reports and tests write it.
func (v Verdict) String() string {
	switch v {
	case VerdictDifferent:
		return "different"
	case VerdictUncertain:
		return "uncertain"
	}
	return "same"
}

// Version is what a title says about its recording.
type Version struct {
	// Kind is the primary classification of the recording.
	Kind VersionKind `json:"kind"`
	// Tags lists every version family the title names, in title order.
	Tags []VersionKind `json:"tags,omitempty"`
	// Label is the title text that named Kind.
	Label string `json:"label,omitempty"`
	// Identity tells two marks of one family apart where the title does:
	// the year of a remaster, or the name of a remix or edit.
	Identity string `json:"identity,omitempty"`
	// BaseTitle is the song title without version tags, upload noise or
	// featured artists.
	BaseTitle string `json:"baseTitle"`
	// Featured lists the artists a feat./with clause in the title names.
	Featured []string `json:"featured,omitempty"`

	marks []mark
}

// IsOriginal reports whether the title names the plain released recording.
func (v Version) IsOriginal() bool { return v.Kind == VersionOriginal || v.Kind == "" }

type mark struct {
	family   VersionKind
	identity string
	label    string
}

// markWords maps the words of a mark, as a title writes them, to the family
// they name. A family is looked for in this order, so that "(DJ Snake
// Remix)" is a remix, not a DJ edit, and "(Sped Up + Reverb)" is a sped-up
// take.
var markWords = []struct {
	family VersionKind
	words  []string
}{
	{VersionMashup, []string{"mashup", "mash up", "vs", "versus", "medley", "串烧", "串燒", "混剪", "メドレー"}},
	{VersionSped, []string{"sped up", "spedup", "speed up", "sped", "nightcore", "slowed", "reverb", "加速版", "降速版", "加速", "降速"}},
	{VersionInstrumental, []string{"instrumental", "karaoke", "backing track", "off vocal", "offvocal", "inst", "伴奏", "纯音乐", "純音樂", "インスト", "カラオケ", "カラオケ版"}},
	{VersionRemix, []string{"remix", "remixed", "rmx", "bootleg", "remix版", "混音版"}},
	{VersionDJ, []string{"dj版", "dj version", "dj mix", "dj", "电音版", "電音版", "电音", "電音"}},
	{VersionLive, []string{"live", "live版", "en vivo", "ao vivo", "现场版", "現場版", "现场", "現場", "演唱会", "演唱會", "ライブ", "ライブ版"}},
	{VersionAcoustic, []string{"acoustic", "acoustic version", "unplugged", "不插电", "不插電", "アコースティック"}},
	{VersionCover, []string{"cover", "covered", "tribute", "翻唱", "翻自", "カバー", "歌ってみた"}},
	{VersionEdit, []string{"radio edit", "short edit", "short version", "short ver", "short video", "tv size", "tv ver", "tv version", "anime ver", "anime version", "edit", "剪辑", "剪輯", "剪辑版", "剪輯版", "片段", "高潮版", "抖音版", "短视频", "短視頻", "short"}},
	{VersionRemaster, []string{"remaster", "remastered", "remasters", "remaster版", "母带", "母帶", "重制版", "重製版"}},
	{VersionOriginal, []string{"original", "original mix", "原唱", "原曲", "原版", "オリジナル"}},
}

// ParseVersion reads what a title says about its recording. It reads marks
// from the end of a title only, in brackets or after a dash, colon or pipe,
// so that a song whose own name holds a word of versions, as "Live and Let
// Die", keeps it.
func ParseVersion(title string) Version {
	rest := strings.TrimSpace(norm.NFKC.String(title))
	original := rest
	var marks []mark
	var featured []string
	for range 6 { // a title holds few tags
		head, tail, bracketed, ok := cutTrailing(rest)
		if !ok || strings.TrimSpace(tail) == "" {
			break
		}
		if names, ok := featuredOf(tail, bracketed); ok {
			featured = append(featured, names...)
			rest = head
			continue
		}
		if m, ok := markOf(tail); ok {
			marks = append(marks, m)
			rest = head
			continue
		}
		if isNoise(tail) {
			rest = head
			continue
		}
		break
	}
	// A feat./ft. clause can sit inline, as in "Title ft. Artist (Official
	// Video)", before the trailing tags were removed.
	if names, head, ok := cutInlineFeat(rest); ok {
		featured = append(featured, names...)
		rest = head
	}
	// Also catch a bracketed with-clause left in the middle.
	if names, head, ok := cutBracketWith(rest); ok {
		featured = append(featured, names...)
		rest = head
	}
	base := strings.TrimSpace(strings.Trim(rest, " \t-–—:|·"))
	if base == "" {
		base = original
	}
	// Reverse marks into title order.
	for i, j := 0, len(marks)-1; i < j; i, j = i+1, j-1 {
		marks[i], marks[j] = marks[j], marks[i]
	}
	v := Version{BaseTitle: base, Featured: dedupeStrings(featured), marks: marks}
	seen := map[VersionKind]bool{}
	for _, m := range marks {
		if !seen[m.family] {
			seen[m.family] = true
			v.Tags = append(v.Tags, m.family)
		}
	}
	// Kind is the first family in priority order, original if none.
	for _, f := range markWords {
		if seen[f.family] && f.family != VersionOriginal {
			v.Kind = f.family
			break
		}
	}
	if v.Kind == "" {
		v.Kind = VersionOriginal
	}
	// Label and Identity describe the primary kind's first mark.
	for _, m := range marks {
		if m.family == v.Kind {
			v.Label, v.Identity = m.label, m.identity
			break
		}
	}
	return v
}

// cutTrailing cuts the last part of a title: one in brackets at its end, or
// after a dash, a colon or a pipe.
func cutTrailing(t string) (head, tail string, bracketed, ok bool) {
	for _, b := range [...][2]string{{"(", ")"}, {"[", "]"}, {"（", "）"}, {"【", "】"}} {
		if !strings.HasSuffix(t, b[1]) {
			continue
		}
		if i := strings.LastIndex(t, b[0]); i > 0 {
			return strings.TrimSpace(t[:i]), strings.TrimSpace(t[i+len(b[0]) : len(t)-len(b[1])]), true, true
		}
	}
	at, sep := -1, ""
	for _, s := range []string{" - ", " – ", " — ", ": ", "：", " | "} {
		if i := strings.LastIndex(t, s); i > at {
			at, sep = i, s
		}
	}
	if at > 0 {
		return strings.TrimSpace(t[:at]), strings.TrimSpace(t[at+len(sep):]), false, true
	}
	return t, "", false, false
}

var (
	featClause  = regexp.MustCompile(`(?i)^(?:feat\.?|ft\.?|featuring)\s+(.+)$`)
	withClause  = regexp.MustCompile(`(?i)^with\s+(.+)$`)
	inlineFeat  = regexp.MustCompile(`(?i)(?:^|[\s\(\[])(?:feat\.?|ft\.?|featuring)\s+([^\)\]]+)`)
	bracketWith = regexp.MustCompile(`(?i)\s*[\(\[]\s*with\s+([^\)\]]+)[\)\]]`)
)

func featuredOf(tail string, bracketed bool) ([]string, bool) {
	tail = strings.TrimSpace(tail)
	m := featClause.FindStringSubmatch(tail)
	if m == nil && bracketed {
		m = withClause.FindStringSubmatch(tail)
	}
	if m == nil {
		return nil, false
	}
	return splitFeatured(m[1]), true
}

func cutInlineFeat(s string) ([]string, string, bool) {
	loc := inlineFeat.FindStringSubmatchIndex(s)
	if loc == nil {
		return nil, s, false
	}
	names := splitFeatured(s[loc[2]:loc[3]])
	rest := strings.TrimSpace(s[:loc[0]] + s[loc[1]:])
	return names, rest, len(names) > 0
}

func cutBracketWith(s string) ([]string, string, bool) {
	loc := bracketWith.FindStringSubmatchIndex(s)
	if loc == nil {
		return nil, s, false
	}
	names := splitFeatured(s[loc[2]:loc[3]])
	rest := strings.TrimSpace(s[:loc[0]] + s[loc[1]:])
	return names, rest, len(names) > 0
}

var featuredJoiners = regexp.MustCompile(`(?i)\s*(?:,|&|\band\b|\bx\b)\s*`)

func splitFeatured(s string) []string {
	var out []string
	for _, part := range featuredJoiners.Split(strings.TrimSpace(s), -1) {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func dedupeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		k := strings.ToLower(strings.TrimSpace(s))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
}

// markOf reads what a part of a title says of its recording.
func markOf(s string) (mark, bool) {
	folded, tokens := foldMark(s)
	if folded == "" {
		return mark{}, false
	}
	padded := " " + folded + " "
	for _, f := range markWords {
		for _, w := range f.words {
			hit := false
			if strings.Contains(w, " ") {
				hit = strings.Contains(padded, " "+w+" ")
			} else {
				for _, t := range tokens {
					if t == w {
						hit = true
						break
					}
				}
			}
			if !hit {
				continue
			}
			m := mark{family: f.family, label: s}
			m.identity = markIdentity(tokens, f.family)
			return m, true
		}
	}
	return mark{}, false
}

// foldMark lowercases a mark and cuts it into words, keeping the letters,
// numbers and ideographs of every script.
func foldMark(s string) (string, []string) {
	var b strings.Builder
	for _, r := range strings.ToLower(norm.NFKC.String(s)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	tokens := strings.Fields(b.String())
	return strings.Join(tokens, " "), tokens
}

// markIdentity is what tells two marks of one family apart: the numbers of
// a remaster's year, or the remaining words of a remix or edit's name.
func markIdentity(tokens []string, family VersionKind) string {
	if family == VersionRemaster {
		var years []string
		for _, t := range tokens {
			if strings.Trim(t, "0123456789") == "" {
				years = append(years, t)
			}
		}
		return strings.Join(years, " ")
	}
	var skip map[string]bool
	switch family {
	case VersionRemix:
		skip = map[string]bool{"remix": true, "remixed": true, "rmx": true, "bootleg": true, "remix版": true, "混音版": true,
			"dj": true, "version": true, "ver": true, "mix": true}
	case VersionDJ:
		skip = map[string]bool{"dj": true, "dj版": true, "dj version": true, "dj mix": true, "mix": true,
			"version": true, "ver": true, "电音": true, "電音": true, "电音版": true, "電音版": true}
	case VersionEdit:
		skip = map[string]bool{"edit": true, "剪辑": true, "剪輯": true, "剪辑版": true, "剪輯版": true,
			"片段": true, "高潮版": true, "抖音版": true, "短视频": true, "短視頻": true,
			"version": true, "ver": true, "video": true}
	default:
		return ""
	}
	var rest []string
	for _, t := range tokens {
		if !skip[t] {
			rest = append(rest, t)
		}
	}
	return strings.Join(rest, " ")
}

// noiseWords name a release or an upload rather than the song.
var noiseWords = map[string]bool{
	"official": true, "video": true, "audio": true, "lyric": true, "lyrics": true,
	"visualizer": true, "visualiser": true, "mv": true, "m": true, "hd": true, "4k": true,
	"deluxe": true, "edition": true, "mono": true, "stereo": true, "explicit": true,
	"clean": true, "full": true, "color": true, "coded": true, "version": true,
}

func isNoise(s string) bool {
	folded, tokens := foldMark(s)
	if folded == "" {
		return false
	}
	// Phrases that carry no single word of the list above.
	for _, phrase := range []string{"official video", "music video", "official audio", "lyric video", "color coded", "full ver", "full version", "m v"} {
		if folded == phrase || strings.Contains(folded, phrase) {
			return true
		}
	}
	for _, t := range tokens {
		if noiseWords[t] {
			return true
		}
	}
	return false
}

// families groups the marks of a version by family, keeping the identity of
// each.
func versionFamilies(v Version) map[VersionKind]string {
	out := map[VersionKind]string{}
	marks := v.marks
	if len(marks) == 0 && v.Kind != "" && v.Kind != VersionOriginal {
		marks = []mark{{family: v.Kind, identity: v.Identity}}
	}
	for _, m := range marks {
		if m.family == VersionOriginal {
			continue
		}
		if _, ok := out[m.family]; !ok {
			out[m.family] = m.identity
		}
	}
	return out
}

// CompareVersions tells whether two parsed titles name the same recording,
// another one, or something their metadata cannot decide.
func CompareVersions(a, b Version) Verdict {
	fa, fb := versionFamilies(a), versionFamilies(b)
	uncertain := false
	// A mark of another recording on one side alone: a live take against
	// the studio one, an instrumental against the sung one, an edit against
	// the full song.
	for f, ia := range fa {
		if f == VersionRemaster {
			continue
		}
		ib, ok := fb[f]
		if !ok {
			return VerdictDifferent
		}
		switch f {
		case VersionRemix, VersionEdit, VersionDJ:
			if ia != ib {
				if ia == "" || ib == "" {
					uncertain = true
				} else {
					return VerdictDifferent
				}
			}
		}
	}
	for f, ib := range fb {
		if f == VersionRemaster {
			continue
		}
		ia, ok := fa[f]
		if !ok {
			return VerdictDifferent
		}
		if f == VersionRemix || f == VersionEdit || f == VersionDJ {
			if ia != ib {
				if ia == "" || ib == "" {
					uncertain = true
				} else {
					return VerdictDifferent
				}
			}
		}
	}
	// Two masters: the same one when their titles agree, and else one the
	// metadata cannot tell from the other.
	if ra, ok := fa[VersionRemaster]; ok {
		if rb, ok := fb[VersionRemaster]; ok && ra != "" && rb != "" && ra != rb {
			uncertain = true
		}
	}
	if uncertain {
		return VerdictUncertain
	}
	return VerdictSame
}

// MarkVerdict tells what two titles say of the recordings they name,
// without the artist gate Judge adds.
func MarkVerdict(trackTitle, matchedTitle string) Verdict {
	return CompareVersions(ParseVersion(trackTitle), ParseVersion(matchedTitle))
}

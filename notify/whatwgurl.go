package main

// Addresses as a browser (and Node's URL) reads them, the WHATWG URL
// Standard, for what the plugin does with them: the preset's addresses,
// a node's link (its href is what people get), gosidian's resume address
// (absolute or a path) and a file's ticket. net/url follows RFC 3986,
// which reads some addresses otherwise (no "/" for an empty path, no
// default port taken out, no dot segments resolved, no IDNA).

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var errInvalidURL = errors.New("Invalid URL")

var specialPorts = map[string]string{"http": "80", "https": "443", "ws": "80", "wss": "443", "ftp": "21", "file": ""}

// webURL is a parsed address.
type webURL struct {
	scheme   string
	username string
	password string
	host     string
	hasHost  bool
	port     string
	path     []string
	opaque   bool
	opath    string
	query    *string
	fragment *string
}

func (u *webURL) special() bool {
	_, ok := specialPorts[u.scheme]
	return ok
}

func (u *webURL) protocol() string { return u.scheme + ":" }

// hostPort is URL.host: the host, and the port when it is not the
// default.
func (u *webURL) hostPort() string {
	if u.port != "" {
		return u.host + ":" + u.port
	}
	return u.host
}

func (u *webURL) origin() string {
	switch u.scheme {
	case "http", "https", "ws", "wss", "ftp":
		return u.scheme + "://" + u.hostPort()
	}
	return "null"
}

func (u *webURL) pathname() string {
	if u.opaque {
		return u.opath
	}
	var b strings.Builder
	for _, s := range u.path {
		b.WriteByte('/')
		b.WriteString(s)
	}
	return b.String()
}

func (u *webURL) search() string {
	if u.query == nil || *u.query == "" {
		return ""
	}
	return "?" + *u.query
}

func (u *webURL) hash() string {
	if u.fragment == nil || *u.fragment == "" {
		return ""
	}
	return "#" + *u.fragment
}

func (u *webURL) href() string {
	var b strings.Builder
	b.WriteString(u.scheme + ":")
	if u.hasHost {
		b.WriteString("//")
		if u.username != "" || u.password != "" {
			b.WriteString(u.username)
			if u.password != "" {
				b.WriteString(":" + u.password)
			}
			b.WriteByte('@')
		}
		b.WriteString(u.hostPort())
	} else if !u.opaque && len(u.path) > 1 && u.path[0] == "" {
		b.WriteString("/.")
	}
	b.WriteString(u.pathname())
	if u.query != nil {
		b.WriteString("?" + *u.query)
	}
	if u.fragment != nil {
		b.WriteString("#" + *u.fragment)
	}
	return b.String()
}

// searchParams reads the query as URLSearchParams does.
func (u *webURL) searchParams() [][2]string {
	if u.query == nil {
		return nil
	}
	return parseFormQuery(*u.query)
}

func parseFormQuery(q string) [][2]string {
	var out [][2]string
	for _, part := range strings.Split(q, "&") {
		if part == "" {
			continue
		}
		name, value, _ := strings.Cut(part, "=")
		out = append(out, [2]string{formDecode(name), formDecode(value)})
	}
	return out
}

func formDecode(s string) string {
	return string(toValidUTF8(percentDecode(strings.ReplaceAll(s, "+", " "))))
}

func toValidUTF8(b []byte) []byte {
	if utf8.Valid(b) {
		return b
	}
	return []byte(strings.ToValidUTF8(string(b), "\uFFFD"))
}

func percentDecode(s string) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			v, _ := strconv.ParseUint(s[i+1:i+3], 16, 8)
			out = append(out, byte(v))
			i += 2
			continue
		}
		out = append(out, s[i])
	}
	return out
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// The percent-encode sets.
func inC0Set(c rune) bool { return c < 0x20 || c > 0x7e }
func inFragmentSet(c rune) bool {
	return inC0Set(c) || c == ' ' || c == '"' || c == '<' || c == '>' || c == '`'
}
func inQuerySet(c rune) bool {
	return inC0Set(c) || c == ' ' || c == '"' || c == '#' || c == '<' || c == '>'
}
func inSpecialQuerySet(c rune) bool { return inQuerySet(c) || c == '\'' }
func inPathSet(c rune) bool {
	return inQuerySet(c) || c == '?' || c == '^' || c == '`' || c == '{' || c == '}'
}
func inUserinfoSet(c rune) bool {
	return inPathSet(c) || c == '/' || c == ':' || c == ';' || c == '=' || c == '@' || (c >= '[' && c <= ']') || c == '|'
}

func percentEncode(s string, set func(rune) bool) string {
	var b strings.Builder
	for _, r := range s {
		if !set(r) {
			b.WriteRune(r)
			continue
		}
		var buf [4]byte
		n := utf8.EncodeRune(buf[:], r)
		for _, x := range buf[:n] {
			b.WriteString("%" + strings.ToUpper(strconv.FormatUint(uint64(x)>>4, 16)) + strings.ToUpper(strconv.FormatUint(uint64(x)&15, 16)))
		}
	}
	return b.String()
}

// encodeURIComponent is JavaScript's.
func encodeURIComponent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteString("%" + strings.ToUpper(hex2(c)))
	}
	return b.String()
}

func hex2(c byte) string {
	const h = "0123456789abcdef"
	return string([]byte{h[c>>4], h[c&15]})
}

// parseURL is new URL(input, base).
func parseURL(input string, base *webURL) (*webURL, error) {
	input = strings.TrimFunc(input, func(r rune) bool { return r <= 0x20 })
	input = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, input)
	scheme, rest, ok := splitScheme(input)
	if !ok {
		if base == nil || base.opaque {
			return nil, errInvalidURL
		}
		return parseRelative(input, base)
	}
	u := &webURL{scheme: scheme}
	if u.special() {
		if scheme == "file" {
			return parseFile(u, rest)
		}
		if base != nil && base.scheme == scheme && !strings.HasPrefix(rest, "//") {
			return parseRelative(rest, base)
		}
		rest = strings.TrimLeft(rest, `/\`)
		return parseAuthority(u, rest)
	}
	if strings.HasPrefix(rest, "//") {
		return parseAuthority(u, rest[2:])
	}
	if strings.HasPrefix(rest, "/") {
		return parsePathEtc(u, rest)
	}
	// An opaque path: up to ? or #.
	end := strings.IndexAny(rest, "?#")
	opath := rest
	if end >= 0 {
		opath = rest[:end]
	}
	u.opaque = true
	u.opath = percentEncode(opath, inC0Set)
	return parseQueryFragment(u, rest[len(opath):])
}

func splitScheme(s string) (string, string, bool) {
	if s == "" || !isASCIIAlpha(s[0]) {
		return "", "", false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == ':' {
			return strings.ToLower(s[:i]), s[i+1:], true
		}
		if !isASCIIAlpha(c) && !(c >= '0' && c <= '9') && c != '+' && c != '-' && c != '.' {
			return "", "", false
		}
	}
	return "", "", false
}

func isASCIIAlpha(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

func parseFile(u *webURL, rest string) (*webURL, error) {
	u.hasHost = true
	rest = strings.ReplaceAll(rest, `\`, "/")
	if strings.HasPrefix(rest, "//") {
		rest = rest[2:]
		end := strings.IndexAny(rest, "/?#")
		if end < 0 {
			end = len(rest)
		}
		h := rest[:end]
		if h != "" && !strings.EqualFold(h, "localhost") {
			host, err := parseHost(h, true)
			if err != nil {
				return nil, err
			}
			u.host = host
		}
		rest = rest[end:]
	}
	return parsePathEtc(u, rest)
}

// parseAuthority reads userinfo@host:port, then the rest.
func parseAuthority(u *webURL, rest string) (*webURL, error) {
	stops := "/?#"
	if u.special() {
		stops = `/?#\`
	}
	end := strings.IndexAny(rest, stops)
	if end < 0 {
		end = len(rest)
	}
	auth := rest[:end]
	rest = rest[end:]
	if at := strings.LastIndexByte(auth, '@'); at >= 0 {
		info := auth[:at]
		auth = auth[at+1:]
		user, pass, _ := strings.Cut(info, ":")
		u.username = percentEncode(user, inUserinfoSet)
		u.password = percentEncode(pass, inUserinfoSet)
	}
	hostPart, port := auth, ""
	if i := strings.LastIndexByte(auth, ':'); i >= 0 && !strings.Contains(auth[i:], "]") {
		hostPart, port = auth[:i], auth[i+1:]
	}
	if hostPart == "" {
		if u.special() {
			return nil, errInvalidURL
		}
		if port != "" || u.username != "" || u.password != "" {
			return nil, errInvalidURL
		}
	}
	host, err := parseHost(hostPart, u.special())
	if err != nil {
		return nil, err
	}
	u.host, u.hasHost = host, true
	if port != "" {
		for i := 0; i < len(port); i++ {
			if port[i] < '0' || port[i] > '9' {
				return nil, errInvalidURL
			}
		}
		n, err := strconv.Atoi(strings.TrimLeft(port, "0") + "0")
		if err != nil || n/10 > 65535 {
			return nil, errInvalidURL
		}
		p := strconv.Itoa(n / 10)
		if p != specialPorts[u.scheme] || !u.special() {
			u.port = p
		}
	}
	return parsePathEtc(u, rest)
}

func parseRelative(input string, base *webURL) (*webURL, error) {
	u := &webURL{scheme: base.scheme, username: base.username, password: base.password, host: base.host, hasHost: base.hasHost, port: base.port}
	special := u.special()
	isSlash := func(c byte) bool { return c == '/' || (special && c == '\\') }
	switch {
	case input == "":
		u.path = append([]string(nil), base.path...)
		u.query = base.query
		return u, nil
	case isSlash(input[0]):
		if len(input) > 1 && isSlash(input[1]) {
			if special {
				return parseAuthority(&webURL{scheme: u.scheme}, strings.TrimLeft(input, `/\`))
			}
			return parseAuthority(&webURL{scheme: u.scheme}, input[2:])
		}
		return parsePathEtc(u, input)
	case input[0] == '?':
		u.path = append([]string(nil), base.path...)
		return parseQueryFragment(u, input)
	case input[0] == '#':
		u.path = append([]string(nil), base.path...)
		u.query = base.query
		return parseQueryFragment(u, input)
	}
	u.path = append([]string(nil), base.path...)
	if len(u.path) > 0 {
		u.path = u.path[:len(u.path)-1]
	}
	return parsePath(u, input)
}

// parsePathEtc reads a path that starts at the root (or is empty), then
// the query and the fragment.
func parsePathEtc(u *webURL, rest string) (*webURL, error) {
	u.path = nil
	if rest != "" && (rest[0] == '/' || (u.special() && rest[0] == '\\')) {
		rest = rest[1:]
	} else if rest == "" || rest[0] == '?' || rest[0] == '#' {
		if u.special() {
			u.path = []string{""}
		}
		return parseQueryFragment(u, rest)
	}
	return parsePath(u, rest)
}

func parsePath(u *webURL, rest string) (*webURL, error) {
	end := strings.IndexAny(rest, "?#")
	p := rest
	if end >= 0 {
		p = rest[:end]
	}
	tail := rest[len(p):]
	var segs []string
	if u.special() {
		segs = splitAny(p, `/\`)
	} else {
		segs = strings.Split(p, "/")
	}
	for i, s := range segs {
		last := i == len(segs)-1
		lower := strings.ToLower(s)
		switch {
		case lower == ".." || lower == ".%2e" || lower == "%2e." || lower == "%2e%2e":
			if len(u.path) > 0 {
				u.path = u.path[:len(u.path)-1]
			}
			if last {
				u.path = append(u.path, "")
			}
		case lower == "." || lower == "%2e":
			if last {
				u.path = append(u.path, "")
			}
		default:
			u.path = append(u.path, percentEncode(s, inPathSet))
		}
	}
	return parseQueryFragment(u, tail)
}

func splitAny(s, seps string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(seps, s[i]) >= 0 {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func parseQueryFragment(u *webURL, rest string) (*webURL, error) {
	if strings.HasPrefix(rest, "?") {
		q := rest[1:]
		frag := ""
		hasFrag := false
		if i := strings.IndexByte(q, '#'); i >= 0 {
			q, frag, hasFrag = q[:i], q[i+1:], true
		}
		set := inQuerySet
		if u.special() {
			set = inSpecialQuerySet
		}
		enc := percentEncode(q, set)
		u.query = &enc
		if hasFrag {
			f := percentEncode(frag, inFragmentSet)
			u.fragment = &f
		}
		return u, nil
	}
	if strings.HasPrefix(rest, "#") {
		f := percentEncode(rest[1:], inFragmentSet)
		u.fragment = &f
	}
	return u, nil
}

// parseHost reads a host: an IPv6 address in brackets, an IPv4 address
// (in any of the forms a browser takes), a domain made ASCII (IDNA), or
// for another scheme an opaque host.
func parseHost(s string, special bool) (string, error) {
	if strings.HasPrefix(s, "[") {
		if !strings.HasSuffix(s, "]") {
			return "", errInvalidURL
		}
		return parseIPv6(s[1 : len(s)-1])
	}
	if !special {
		for _, r := range s {
			if strings.ContainsRune("\x00\t\n\r #/:<>?@[\\]^|", r) {
				return "", errInvalidURL
			}
		}
		return percentEncode(s, inC0Set), nil
	}
	domain := string(toValidUTF8(percentDecode(s)))
	ascii, err := domainToASCII(domain)
	if err != nil || ascii == "" {
		return "", errInvalidURL
	}
	for _, r := range ascii {
		if r <= 0x20 || r == 0x7f || strings.ContainsRune("#%/:<>?@[\\]^|", r) {
			return "", errInvalidURL
		}
	}
	if endsInNumber(ascii) {
		return parseIPv4(ascii)
	}
	return ascii, nil
}

func endsInNumber(s string) bool {
	parts := strings.Split(s, ".")
	if parts[len(parts)-1] == "" {
		if len(parts) == 1 {
			return false
		}
		parts = parts[:len(parts)-1]
	}
	last := parts[len(parts)-1]
	if last != "" && strings.Trim(last, "0123456789") == "" {
		return true
	}
	_, ok := ipv4Number(last)
	return ok
}

func ipv4Number(s string) (uint64, bool) {
	if s == "" {
		return 0, false
	}
	base := 10
	switch {
	case len(s) >= 2 && (s[:2] == "0x" || s[:2] == "0X"):
		s, base = s[2:], 16
	case len(s) >= 2 && s[0] == '0':
		s, base = s[1:], 8
	}
	if s == "" {
		return 0, true
	}
	n, err := strconv.ParseUint(s, base, 64)
	if err != nil {
		var ne *strconv.NumError
		if errors.As(err, &ne) && ne.Err == strconv.ErrRange {
			return 1 << 40, true
		}
		return 0, false
	}
	return n, true
}

func parseIPv4(s string) (string, error) {
	parts := strings.Split(s, ".")
	if parts[len(parts)-1] == "" && len(parts) > 1 {
		parts = parts[:len(parts)-1]
	}
	if len(parts) > 4 {
		return "", errInvalidURL
	}
	nums := make([]uint64, len(parts))
	for i, p := range parts {
		n, ok := ipv4Number(p)
		if !ok {
			return "", errInvalidURL
		}
		nums[i] = n
	}
	for _, n := range nums[:len(nums)-1] {
		if n > 255 {
			return "", errInvalidURL
		}
	}
	last := nums[len(nums)-1]
	if last >= 1<<(8*(5-len(nums))) {
		return "", errInvalidURL
	}
	v := last
	for i, n := range nums[:len(nums)-1] {
		v += n << (8 * (3 - i))
	}
	return strconv.FormatUint(v>>24, 10) + "." + strconv.FormatUint(v>>16&255, 10) + "." + strconv.FormatUint(v>>8&255, 10) + "." + strconv.FormatUint(v&255, 10), nil
}

func parseIPv6(s string) (string, error) {
	if !strings.Contains(s, ":") || strings.Contains(s, "%") {
		return "", errInvalidURL
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return "", errInvalidURL
	}
	ip = ip.To16()
	var pieces [8]uint16
	for i := range pieces {
		pieces[i] = uint16(ip[2*i])<<8 | uint16(ip[2*i+1])
	}
	// The longest run of two or more zero pieces, the first of equals.
	best, bestLen := -1, 1
	for i := 0; i < 8; {
		if pieces[i] != 0 {
			i++
			continue
		}
		j := i
		for j < 8 && pieces[j] == 0 {
			j++
		}
		if j-i > bestLen {
			best, bestLen = i, j-i
		}
		i = j
	}
	var b strings.Builder
	b.WriteByte('[')
	for i := 0; i < 8; i++ {
		if i == best {
			if i == 0 {
				b.WriteString("::")
			} else {
				b.WriteByte(':')
			}
			i += bestLen - 1
			continue
		}
		b.WriteString(strconv.FormatUint(uint64(pieces[i]), 16))
		if i < 7 {
			b.WriteByte(':')
		}
	}
	b.WriteByte(']')
	return b.String(), nil
}

// domainToASCII is UTS 46 as browsers apply it, in short: the labels
// lower case and NFKC, those that are not ASCII in punycode.
func domainToASCII(d string) (string, error) {
	ascii := true
	for i := 0; i < len(d); i++ {
		if d[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return strings.ToLower(d), nil
	}
	d = strings.Map(func(r rune) rune {
		switch r {
		case '\u3002', '\uff0e', '\uff61':
			return '.'
		case '\u00ad', '\u200b', '\u2060', '\ufeff':
			return -1
		}
		return unicode.ToLower(r)
	}, d)
	d = norm.NFKC.String(d)
	labels := strings.Split(d, ".")
	for i, l := range labels {
		if isASCII(l) {
			labels[i] = strings.ToLower(l)
			continue
		}
		p, err := punycodeEncode(l)
		if err != nil {
			return "", err
		}
		labels[i] = "xn--" + p
	}
	return strings.Join(labels, "."), nil
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// punycodeEncode is RFC 3492's encoding of a label.
func punycodeEncode(s string) (string, error) {
	const (
		base        = 36
		tMin        = 1
		tMax        = 26
		skew        = 38
		damp        = 700
		initialBias = 72
		initialN    = 128
	)
	runes := []rune(s)
	var out []byte
	for _, r := range runes {
		if r < 0x80 {
			out = append(out, byte(r))
		}
	}
	b := len(out)
	h := b
	if b > 0 {
		out = append(out, '-')
	}
	n, delta, bias := rune(initialN), 0, initialBias
	digit := func(d int) byte {
		if d < 26 {
			return byte('a' + d)
		}
		return byte('0' + d - 26)
	}
	adapt := func(delta, numPoints int, first bool) int {
		if first {
			delta /= damp
		} else {
			delta /= 2
		}
		delta += delta / numPoints
		k := 0
		for delta > ((base-tMin)*tMax)/2 {
			delta /= base - tMin
			k += base
		}
		return k + (base-tMin+1)*delta/(delta+skew)
	}
	for h < len(runes) {
		m := rune(0x7fffffff)
		for _, r := range runes {
			if r >= n && r < m {
				m = r
			}
		}
		delta += int(m-n) * (h + 1)
		n = m
		for _, r := range runes {
			if r < n {
				delta++
			}
			if r == n {
				q := delta
				for k := base; ; k += base {
					t := k - bias
					if t < tMin {
						t = tMin
					} else if t > tMax {
						t = tMax
					}
					if q < t {
						break
					}
					out = append(out, digit(t+(q-t)%(base-t)))
					q = (q - t) / (base - t)
				}
				out = append(out, digit(q))
				bias = adapt(delta, h+1, h == b)
				delta = 0
				h++
			}
		}
		delta++
		n++
	}
	return string(out), nil
}

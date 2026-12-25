package deadkey

import (
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Standard X11 dead keysym values (from X11 keysymdef.h).
const (
	KeyDeadGrave                uint32 = 0xfe50
	KeyDeadAcute                uint32 = 0xfe51
	KeyDeadCircumflex           uint32 = 0xfe52
	KeyDeadTilde                uint32 = 0xfe53
	KeyDeadMacron               uint32 = 0xfe54
	KeyDeadBreve                uint32 = 0xfe55
	KeyDeadAbovedot             uint32 = 0xfe56
	KeyDeadDiaeresis            uint32 = 0xfe57
	KeyDeadAbovering            uint32 = 0xfe58
	KeyDeadDoubleacute          uint32 = 0xfe59
	KeyDeadCaron                uint32 = 0xfe5a
	KeyDeadCedilla              uint32 = 0xfe5b
	KeyDeadOgonek               uint32 = 0xfe5c
	KeyDeadIota                 uint32 = 0xfe5d
	KeyDeadBelowdot             uint32 = 0xfe60
	KeyDeadHook                 uint32 = 0xfe61
	KeyDeadHorn                 uint32 = 0xfe62
	KeyDeadStroke               uint32 = 0xfe63
	KeyDeadAbovecomma           uint32 = 0xfe64
	KeyDeadAbovereversedcomma   uint32 = 0xfe65
	KeyDeadDoublegrave          uint32 = 0xfe66
	KeyDeadBelowring            uint32 = 0xfe67
	KeyDeadBelowmacron          uint32 = 0xfe68
	KeyDeadBelowcircumflex      uint32 = 0xfe69
	KeyDeadBelowtilde           uint32 = 0xfe6a
	KeyDeadBelowbreve           uint32 = 0xfe6b
	KeyDeadBelowdiaeresis       uint32 = 0xfe6c
	KeyDeadInvertedbreve        uint32 = 0xfe6d
	KeyDeadBelowcomma           uint32 = 0xfe6e
)

type deadSpec struct {
	combining rune
	spacing   rune
	spaceOut  rune
}

var deadSpecs = map[uint32]deadSpec{
	KeyDeadGrave:              {combining: '\u0300', spacing: '`', spaceOut: '`'},
	KeyDeadAcute:              {combining: '\u0301', spacing: '´', spaceOut: '\''},
	KeyDeadCircumflex:         {combining: '\u0302', spacing: '^', spaceOut: '^'},
	KeyDeadTilde:              {combining: '\u0303', spacing: '~', spaceOut: '~'},
	KeyDeadMacron:             {combining: '\u0304', spacing: '¯', spaceOut: '¯'},
	KeyDeadBreve:              {combining: '\u0306', spacing: '˘', spaceOut: '˘'},
	KeyDeadAbovedot:           {combining: '\u0307', spacing: '˙', spaceOut: '˙'},
	KeyDeadDiaeresis:          {combining: '\u0308', spacing: '¨', spaceOut: '"'},
	KeyDeadAbovering:          {combining: '\u030a', spacing: '°', spaceOut: '°'},
	KeyDeadDoubleacute:        {combining: '\u030b', spacing: '˝', spaceOut: '˝'},
	KeyDeadCaron:              {combining: '\u030c', spacing: 'ˇ', spaceOut: 'ˇ'},
	KeyDeadCedilla:            {combining: '\u0327', spacing: '¸', spaceOut: '¸'},
	KeyDeadOgonek:             {combining: '\u0328', spacing: '˛', spaceOut: '˛'},
	KeyDeadIota:               {combining: '\u0345', spacing: 'ͺ', spaceOut: 'ͺ'},
	KeyDeadBelowdot:           {combining: '\u0323', spacing: '.', spaceOut: '.'},
	KeyDeadHook:               {combining: '\u0309', spacing: '̉', spaceOut: '̉'},
	KeyDeadHorn:               {combining: '\u031b', spacing: '̛', spaceOut: '̛'},
	KeyDeadStroke:             {combining: '\u0337', spacing: '/', spaceOut: '/'},
	KeyDeadAbovecomma:         {combining: '\u0313', spacing: 'ʼ', spaceOut: 'ʼ'},
	KeyDeadAbovereversedcomma: {combining: '\u0314', spacing: 'ʽ', spaceOut: 'ʽ'},
	KeyDeadDoublegrave:        {combining: '\u030f', spacing: '̏', spaceOut: '̏'},
	KeyDeadBelowring:          {combining: '\u0325', spacing: '̥', spaceOut: '̥'},
	KeyDeadBelowmacron:        {combining: '\u0331', spacing: 'ˍ', spaceOut: 'ˍ'},
	KeyDeadBelowcircumflex:    {combining: '\u032d', spacing: '̭', spaceOut: '̭'},
	KeyDeadBelowtilde:         {combining: '\u0330', spacing: '̰', spaceOut: '̰'},
	KeyDeadBelowbreve:         {combining: '\u032e', spacing: '̮', spaceOut: '̮'},
	KeyDeadBelowdiaeresis:     {combining: '\u0324', spacing: '̤', spaceOut: '̤'},
	KeyDeadInvertedbreve:      {combining: '\u0311', spacing: '̑', spaceOut: '̑'},
	KeyDeadBelowcomma:         {combining: '\u0326', spacing: ',', spaceOut: ','},
}

type deadPair struct {
	dead uint32
	base rune
}

// Pairs that Unicode NFC does not precompose from a single combining mark.
var specialPairs = map[deadPair]rune{
	{KeyDeadStroke, 'l'}: 'ł',
	{KeyDeadStroke, 'L'}: 'Ł',
	{KeyDeadStroke, 'o'}: 'ø',
	{KeyDeadStroke, 'O'}: 'Ø',
	{KeyDeadStroke, 'd'}: 'đ',
	{KeyDeadStroke, 'D'}: 'Đ',
	{KeyDeadStroke, 'h'}: 'ħ',
	{KeyDeadStroke, 'H'}: 'Ħ',
	{KeyDeadStroke, 't'}: 'ŧ',
	{KeyDeadStroke, 'T'}: 'Ŧ',
	{KeyDeadStroke, 'g'}: 'ǥ',
	{KeyDeadStroke, 'G'}: 'Ǥ',
	{KeyDeadStroke, 'b'}: 'ƀ',
	{KeyDeadStroke, 'B'}: 'Ƀ',
	{KeyDeadStroke, 'z'}: 'ƶ',
	{KeyDeadStroke, 'Z'}: 'Ƶ',
}

// Composer tracks a single pending X11 dead keysym and composes it with the
// following base rune via Unicode NFC and standard X11 dead-key overrides.
type Composer struct {
	pending uint32
}

// Reset clears any pending dead key.
func (c *Composer) Reset() {
	c.pending = 0
}

// Pending reports whether a dead key is currently latched.
func (c *Composer) Pending() bool {
	return c.pending != 0
}

func isModifierKeysym(ks uint32) bool {
	return (ks >= 0xffe1 && ks <= 0xffee) ||
		(ks >= 0xfe01 && ks <= 0xfe13) ||
		ks == 0xff7e // Mode_switch
}

// Feed processes an X11 keysym and its uncomposed printable rune (0 if
// non-printable). When consumed is true, the caller must emit out (if non-empty)
// and suppress default text generation for this keypress.
func (c *Composer) Feed(keysym uint32, baseRune rune) (out string, consumed bool) {
	if isModifierKeysym(keysym) {
		return "", false
	}

	if spec, ok := deadSpecs[keysym]; ok {
		if c.pending == keysym {
			c.pending = 0
			return string(spec.spacing), true
		}
		c.pending = keysym
		return "", true
	}

	if c.pending == 0 {
		return "", false
	}

	pending := c.pending
	c.pending = 0

	if baseRune == 0 {
		// Non-printable key (Escape, BackSpace, Return, navigation) cancels
		// the pending dead key.
		return "", true
	}

	spec := deadSpecs[pending]
	if baseRune == ' ' {
		return string(spec.spaceOut), true
	}
	if r, ok := specialPairs[deadPair{dead: pending, base: baseRune}]; ok {
		return string(r), true
	}

	nfc := norm.NFC.String(string([]rune{baseRune, spec.combining}))
	if utf8.RuneCountInString(nfc) == 1 {
		return nfc, true
	}

	// Unmapped pair: match X11/xkbcommon ComposeCancelled semantics.
	return "", true
}

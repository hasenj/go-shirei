package deadkey

import "testing"

func TestComposer(t *testing.T) {
	var c Composer

	type step struct {
		ks       uint32
		r        rune
		wantOut  string
		wantUsed bool
	}

	cases := []struct {
		name  string
		steps []step
	}{
		{
			name: "common compositions",
			steps: []step{
				{KeyDeadAcute, 0, "", true},
				{'e', 'e', "é", true},
				{KeyDeadGrave, 0, "", true},
				{'A', 'A', "À", true},
				{KeyDeadCircumflex, 0, "", true},
				{'o', 'o', "ô", true},
				{KeyDeadTilde, 0, "", true},
				{'n', 'n', "ñ", true},
				{KeyDeadDiaeresis, 0, "", true},
				{'u', 'u', "ü", true},
				{KeyDeadCedilla, 0, "", true},
				{'c', 'c', "ç", true},
				{KeyDeadAbovering, 0, "", true},
				{'a', 'a', "å", true},
				{KeyDeadCaron, 0, "", true},
				{'s', 's', "š", true},
				{KeyDeadStroke, 0, "", true},
				{'l', 'l', "ł", true},
				{KeyDeadStroke, 0, "", true},
				{'O', 'O', "Ø", true},
				{KeyDeadAcute, 0, "", true},
				{'c', 'c', "ć", true},
			},
		},
		{
			name: "double tap spacing and space",
			steps: []step{
				{KeyDeadAcute, 0, "", true},
				{KeyDeadAcute, 0, "´", true},
				{KeyDeadAcute, 0, "", true},
				{' ', ' ', "'", true},
				{KeyDeadDiaeresis, 0, "", true},
				{' ', ' ', "\"", true},
				{KeyDeadGrave, 0, "", true},
				{' ', ' ', "`", true},
				{KeyDeadCircumflex, 0, "", true},
				{' ', ' ', "^", true},
				{KeyDeadTilde, 0, "", true},
				{' ', ' ', "~", true},
			},
		},
		{
			name: "modifiers preserved mid-sequence",
			steps: []step{
				{KeyDeadAcute, 0, "", true},
				{0xffe1, 0, "", false}, // Shift_L
				{0xfe03, 0, "", false}, // ISO_Level3_Shift (AltGr)
				{'E', 'E', "É", true},
			},
		},
		{
			name: "replace dead key and cancel on escape or unmapped",
			steps: []step{
				{KeyDeadAcute, 0, "", true},
				{KeyDeadGrave, 0, "", true}, // replaces pending
				{'e', 'e', "è", true},
				{KeyDeadAcute, 0, "", true},
				{0xff1b, 0, "", true}, // Escape cancels
				{'e', 'e', "", false}, // not consumed after cancel
				{KeyDeadAcute, 0, "", true},
				{'q', 'q', "", true}, // unmapped pair cancels cleanly
				{'a', 'a', "", false},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c.Reset()
			for i, st := range tc.steps {
				out, used := c.Feed(st.ks, st.r)
				if out != st.wantOut || used != st.wantUsed {
					t.Fatalf("step %d (ks=0x%x, r=%q): got (%q, %v), want (%q, %v)",
						i, st.ks, st.r, out, used, st.wantOut, st.wantUsed)
				}
			}
			if c.Pending() {
				t.Fatalf("expected composer to be idle at end of test")
			}
		})
	}
}

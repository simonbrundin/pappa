package imap

import "testing"

func TestDecodeHeaderWindows1252(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "windows-1252 encoded word",
			in:   "=?Windows-1252?Q?VB:_Senior_Technical_Project?=",
			want: "VB: Senior Technical Project",
		},
		{
			name: "windows-1252 with hex escape",
			in:   "=?Windows-1252?Q?Sm=E5lj?= test",
			want: "Smålj test",
		},
		{
			name: "utf-8 stays as is",
			in:   "=?UTF-8?Q?Sm=C3=A5lj?= test",
			want: "Smålj test",
		},
		{
			name: "plain text is untouched",
			in:   "Vanlig rubrik",
			want: "Vanlig rubrik",
		},
		{
			name: "empty string",
			in:   "",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := decodeHeader(tt.in); got != tt.want {
				t.Errorf("decodeHeader(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestDecodeHeaderMixedCharsets(t *testing.T) {
	// En header med både UTF-8 och Windows-1252 kan inte avkodas som en
	// helhet - då avkodas orden var för sig.
	in := "=?UTF-8?Q?Sm=C3=A5lj?= =?Windows-1252?Q?V=E4lkommen?="
	want := "Smålj Välkommen"

	if got := decodeHeader(in); got != want {
		t.Errorf("decodeHeader(%q) = %q, want %q", in, got, want)
	}
}

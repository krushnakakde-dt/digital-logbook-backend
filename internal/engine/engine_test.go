package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type sharedCases struct {
	Formulas []struct {
		Formula string         `json:"formula"`
		Env     map[string]any `json:"env"`
		Result  *float64       `json:"result"`
		Error   bool           `json:"error"`
	} `json:"formulas"`
	Cases []struct {
		Name    string  `json:"name"`
		Schema  Schema  `json:"schema"`
		Context Context `json:"context"`
		Mode    Mode    `json:"mode"`
		Data    Data    `json:"data"`
		Expect  struct {
			Values map[string]any `json:"values"`
			Issues []string       `json:"issues"`
		} `json:"expect"`
	} `json:"cases"`
	SchemaChecks []struct {
		Name   string   `json:"name"`
		Lists  []string `json:"lists"`
		Schema Schema   `json:"schema"`
		Issues []string `json:"issues"`
	} `json:"schema_checks"`
}

func loadCases(t *testing.T) sharedCases {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "engine_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c sharedCases
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// get follows a dotted path through maps and lists.
func get(d any, path string) any {
	for _, p := range strings.Split(path, ".") {
		switch t := d.(type) {
		case map[string]any:
			d = t[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(t) {
				return nil
			}
			d = t[i]
		default:
			return nil
		}
	}
	return d
}

func TestSharedFormulas(t *testing.T) {
	for _, c := range loadCases(t).Formulas {
		f, err := ParseFormula(c.Formula)
		if c.Error {
			if err == nil {
				t.Errorf("%q: want an error", c.Formula)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.Formula, err)
			continue
		}
		got, ok := f.Eval(c.Env)
		switch {
		case c.Result == nil && ok:
			t.Errorf("%q: want empty, got %v", c.Formula, got)
		case c.Result != nil && (!ok || got != *c.Result):
			t.Errorf("%q: want %v, got %v (ok=%v)", c.Formula, *c.Result, got, ok)
		}
	}
}

func TestSharedCases(t *testing.T) {
	for _, c := range loadCases(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			out := Compute(c.Schema, c.Data, c.Context)
			for path, want := range c.Expect.Values {
				if got := get(out, path); !reflect.DeepEqual(got, want) {
					t.Errorf("%s: want %#v, got %#v", path, want, got)
				}
			}
			var got []string
			for _, is := range Validate(c.Schema, out, c.Context, c.Mode) {
				got = append(got, is.Path)
			}
			slices.Sort(got)
			want := slices.Clone(c.Expect.Issues)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("issues: want %v, got %v", want, got)
			}
		})
	}
}

func TestSharedSchemaChecks(t *testing.T) {
	for _, c := range loadCases(t).SchemaChecks {
		t.Run(c.Name, func(t *testing.T) {
			lists := c.Lists
			var got []string
			for _, is := range CheckSchema(c.Schema, func(code string) bool { return slices.Contains(lists, code) }) {
				got = append(got, is.Path)
			}
			slices.Sort(got)
			want := slices.Clone(c.Issues)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("want %v, got %v", want, got)
			}
		})
	}
}

func TestComputeDoesNotChangeInput(t *testing.T) {
	s := Schema{Forms: []Form{{Code: "F01", Name: "x", Layout: LayoutHeader, Fields: []Field{
		{Key: "m", Label: "M", Type: TypeText, Part: PartHeader, AutoFill: AutoMachine},
	}}}}
	in := Data{"F01": map[string]any{"m": "old"}}
	Compute(s, in, Context{Machine: "RBD-1"})
	if get(in, "F01.m") != "old" {
		t.Fatal("Compute must not change its input")
	}
}

func TestInitial(t *testing.T) {
	s := Schema{Forms: []Form{
		{Code: "F01", Name: "x", Layout: LayoutHeader, Fields: []Field{
			{Key: "d", Label: "D", Type: TypeDate, Part: PartHeader, AutoFill: AutoDate},
			{Key: "n", Label: "N", Type: TypeNumber, Part: PartHeader, Default: "5"},
		}},
		{Code: "F02", Name: "y", Layout: LayoutTable, MinRows: 3, Fields: []Field{
			{Key: "sr", Label: "Sr", Type: TypeAutoNumber, Part: PartTable},
			{Key: "t", Label: "T", Type: TypeText, Part: PartTable, Default: "ok"},
		}},
	}}
	d := Initial(s, Context{Date: "2026-12-02"})
	if get(d, "F01.d") != "2026-12-02" || get(d, "F01.n") != 5.0 {
		t.Fatalf("header defaults: %v", d["F01"])
	}
	rows, _ := get(d, "F02.rows").([]any)
	if len(rows) != 3 || get(d, "F02.rows.2.sr") != 3.0 || get(d, "F02.rows.0.t") != "ok" {
		t.Fatalf("table rows: %v", d["F02"])
	}
}

func TestStrip(t *testing.T) {
	s := Schema{Forms: []Form{
		{Code: "F01", Name: "x", Layout: LayoutHeader, Fields: []Field{{Key: "a", Label: "A", Type: TypeText, Part: PartHeader}}},
		{Code: "F02", Name: "y", Layout: LayoutMatrix, MatrixRows: []MatrixRow{{Key: "R1", Label: "R1"}}, Fields: []Field{{Key: "b", Label: "B", Type: TypeText, Part: PartMatrix}}},
	}}
	out := Strip(s, Data{
		"F01": map[string]any{"a": "keep", "junk": 1},
		"F02": map[string]any{"rows": map[string]any{"R1": map[string]any{"b": "keep", "x": 2}, "R9": map[string]any{"b": "drop"}}},
		"F99": map[string]any{"z": 1},
	})
	if len(out) != 2 || get(out, "F01.junk") != nil || get(out, "F01.a") != "keep" || get(out, "F02.rows.R1.x") != nil || get(out, "F02.rows.R9") != nil {
		t.Fatalf("strip: %#v", out)
	}
}

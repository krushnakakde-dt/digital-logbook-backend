package engine

import (
	"regexp"
	"slices"
	"strings"
)

var (
	formCodeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,19}$`)
	fieldKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	rowKeyRe   = regexp.MustCompile(`^[A-Za-z0-9_]{1,40}$`)
)

// reserved words cannot be field keys, because formulas could not use them.
var reserved = []string{"and", "or", "not", "in", "nil", "true", "false", "let", "if", "else",
	"matches", "contains", "startswith", "endswith", "duration", "round", "min", "max", "abs"}

// allowedParts per layout.
var allowedParts = map[string][]string{
	LayoutHeader:       {PartHeader},
	LayoutTable:        {PartTable},
	LayoutHeaderTable:  {PartHeader, PartTable},
	LayoutMatrix:       {PartMatrix},
	LayoutMatrixHeader: {PartHeader, PartMatrix},
}

var masterRefs = []string{"machines", "shifts", "employees"}

// ValidFieldKey reports whether k can be a field key.
func ValidFieldKey(k string) bool {
	return fieldKeyRe.MatchString(k) && !slices.Contains(reserved, strings.ToLower(k))
}

// ValidFormCode reports whether c can be a form code.
func ValidFormCode(c string) bool { return formCodeRe.MatchString(c) }

// ValidRowKey reports whether k can be a matrix row key.
func ValidRowKey(k string) bool { return rowKeyRe.MatchString(k) }

// ValidLayout reports whether l is a known layout.
func ValidLayout(l string) bool { _, ok := allowedParts[l]; return ok }

// ValidType reports whether t is a known field type.
func ValidType(t string) bool { return slices.Contains(AllTypes, t) }

// PartsFor returns the parts a layout allows.
func PartsFor(layout string) []string { return allowedParts[layout] }

// CheckSchema runs the publish checks. listExists tells if a master list code exists.
// Each issue's Path is the form code, or form code + "." + field key.
func CheckSchema(s Schema, listExists func(code string) bool) []Issue {
	var out []Issue
	add := func(form, field, msg string) {
		p := form
		if field != "" {
			p += "." + field
		}
		out = append(out, Issue{Path: p, Form: form, Field: field, Message: msg})
	}
	if len(s.Forms) == 0 {
		add("", "", "Add at least one form.")
		return out
	}
	codes := map[string]bool{}
	for _, f := range s.Forms {
		if !ValidFormCode(f.Code) {
			add(f.Code, "", "Form code must start with a letter and use letters, digits or _.")
		}
		if codes[strings.ToUpper(f.Code)] {
			add(f.Code, "", "Two forms have the code "+f.Code+".")
		}
		codes[strings.ToUpper(f.Code)] = true
		if strings.TrimSpace(f.Name) == "" {
			add(f.Code, "", "The form needs a name.")
		}
		parts, ok := allowedParts[f.Layout]
		if !ok {
			add(f.Code, "", "Unknown layout "+f.Layout+".")
			continue
		}
		if len(f.Fields) == 0 {
			add(f.Code, "", "The form "+f.Name+" has no fields.")
			continue
		}
		if f.isMatrix() {
			if len(f.MatrixRows) == 0 {
				add(f.Code, "", "A matrix form needs at least one row.")
			}
			seen := map[string]bool{}
			for _, r := range f.MatrixRows {
				if !ValidRowKey(r.Key) || strings.TrimSpace(r.Label) == "" {
					add(f.Code, "", "Every matrix row needs a key (letters, digits, _) and a label.")
					break
				}
				if seen[r.Key] {
					add(f.Code, "", "Two matrix rows have the key "+r.Key+".")
				}
				seen[r.Key] = true
			}
		}
		if f.Layout != LayoutHeader && len(f.partFields(f.rowPart())) == 0 {
			add(f.Code, "", "Add at least one "+f.rowPart()+" column.")
		}

		keys := map[string]Field{}
		for _, fl := range f.Fields {
			if _, dup := keys[fl.Key]; dup {
				add(f.Code, fl.Key, "Two fields have the key "+fl.Key+".")
			}
			keys[fl.Key] = fl
		}
		for _, fl := range f.Fields {
			checkField(f, fl, parts, keys, listExists, add)
		}
	}
	return out
}

func checkField(f Form, fl Field, parts []string, keys map[string]Field, listExists func(string) bool, add func(form, field, msg string)) {
	if !ValidFieldKey(fl.Key) {
		add(f.Code, fl.Key, "Key must start with a small letter and use small letters, digits or _ (not a reserved word).")
	}
	if strings.TrimSpace(fl.Label) == "" {
		add(f.Code, fl.Key, "The field needs a label.")
	}
	if !ValidType(fl.Type) {
		add(f.Code, fl.Key, "Unknown type "+fl.Type+".")
		return
	}
	if !slices.Contains(parts, fl.Part) {
		add(f.Code, fl.Key, "The "+f.Layout+" layout has no "+fl.Part+" part.")
	}
	if fl.Min != nil && fl.Max != nil && *fl.Min > *fl.Max {
		add(f.Code, fl.Key, "Min must not be more than max.")
	}
	switch fl.Type {
	case TypeDropdown:
		if len(fl.Options) == 0 {
			add(f.Code, fl.Key, "A dropdown needs options.")
		}
	case TypeLookup:
		ref := fl.MasterRef
		switch {
		case slices.Contains(masterRefs, ref):
		case strings.HasPrefix(ref, "list:") && listExists != nil && listExists(strings.TrimPrefix(ref, "list:")):
		default:
			add(f.Code, fl.Key, "The lookup must point to machines, shifts, employees or an existing list.")
		}
	case TypeCalc, TypeDuration:
		fm, err := ParseFormula(fl.Formula)
		if strings.TrimSpace(fl.Formula) == "" {
			add(f.Code, fl.Key, "Enter a formula.")
		} else if err != nil {
			add(f.Code, fl.Key, err.Error())
		} else {
			for _, ref := range fm.Refs {
				other, ok := keys[ref]
				if !ok {
					add(f.Code, fl.Key, "The formula uses "+ref+", which is not a field of this form.")
					continue
				}
				if other.Part != fl.Part && other.Part != PartHeader {
					add(f.Code, fl.Key, "The formula can use fields of its own part and header fields only ("+ref+").")
				}
				if ref == fl.Key {
					add(f.Code, fl.Key, "The formula cannot use its own field.")
				}
			}
		}
	case TypeAutoNumber:
		if fl.Part != PartTable {
			add(f.Code, fl.Key, "An auto number only works in a table.")
		}
	}
	if fl.AutoFill != "" {
		if !slices.Contains([]string{AutoMachine, AutoShift, AutoDate, AutoOperator}, fl.AutoFill) {
			add(f.Code, fl.Key, "Unknown app value "+fl.AutoFill+".")
		}
		if fl.Part != PartHeader {
			add(f.Code, fl.Key, "App values (machine, shift, date, operator) only work in the header.")
		}
	}
	if fl.ShowTotal {
		if fl.Part == PartHeader {
			add(f.Code, fl.Key, "A total only works on a table or matrix column.")
		}
		if fl.Type != TypeNumber && fl.Type != TypeCalc && fl.Type != TypeDuration {
			add(f.Code, fl.Key, "A total only works on number columns.")
		}
	}
}

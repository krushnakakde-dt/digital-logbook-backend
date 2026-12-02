"""Builds LDC logsheets through the admin API (the same calls the Designer makes), from the Field Dictionary.

Usage:
    python3 backend/scripts/build_ldc.py <base-url> <admin-user> <admin-password> <CODE> [--publish]
    CODE: LDC-RBD | LDC-MWD | LDC-BUN

It creates the logsheet if it is missing, fills its draft (adds or updates forms and fields by code/key),
sets its machines, runs the publish checks, and publishes when --publish is given.
Running it again is safe. It never changes a published version.
"""
import json
import sys
import urllib.error
import urllib.request
import http.cookiejar

H, T, M = "header", "table", "matrix"

COMMON = [
    {"key": "machine_no", "label": "Machine no", "type": "lookup", "master_ref": "machines", "auto_fill": "machine"},
    {"key": "date", "label": "Date", "type": "date", "auto_fill": "date"},
    {"key": "shift", "label": "Shift", "type": "lookup", "master_ref": "shifts", "auto_fill": "shift"},
    {"key": "operator_name", "label": "Operator's Name", "type": "text", "auto_fill": "operator"},
]

FOOTER = [
    {"key": "remarks", "label": "Remarks", "type": "text"},
    {"key": "operator_no", "label": "Operator No", "type": "lookup", "master_ref": "employees"},
    {"key": "operator_sign", "label": "Operator Sign", "type": "signature"},
    {"key": "supervisor_no", "label": "Supervisor No", "type": "lookup", "master_ref": "employees"},
    {"key": "supervisor_sign", "label": "Supervisor Sign", "type": "text"},
]

DOWNTIME_ROWS = [{"key": k, "label": l} for k, l in [
    ("NO_PLAN", "No Plan"), ("NO_FEED", "No Feed"), ("NO_OPERATOR", "No Operator"), ("OTHERS", "Others"),
    ("NO_POWER", "No Power"), ("MECH_MAINT", "Mech Maintenance"), ("ELEC_MAINT", "Electrical Maintenance"), ("SERVICE", "Service")]]

# Two idle slots per downtime row (MWD, BUN paper sheets).
DOWNTIME_TWO_SLOTS = [
    {"key": "idle_1", "label": "Idle", "type": "lookup", "master_ref": "list:idle_slot", "part": M, "section": "Slot 1"},
    {"key": "from_1", "label": "From", "type": "time", "part": M, "required": True, "section": "Slot 1"},
    {"key": "to_1", "label": "To", "type": "time", "part": M, "required": True, "section": "Slot 1"},
    {"key": "hours_1", "label": "Hrs", "type": "duration", "formula": "duration(from_1, to_1)", "part": M, "show_total": True, "section": "Slot 1"},
    {"key": "idle_2", "label": "Idle", "type": "lookup", "master_ref": "list:idle_slot", "part": M, "section": "Slot 2"},
    {"key": "from_2", "label": "From", "type": "time", "part": M, "section": "Slot 2"},
    {"key": "to_2", "label": "To", "type": "time", "part": M, "section": "Slot 2"},
    {"key": "hours_2", "label": "Hrs", "type": "duration", "formula": "duration(from_2, to_2)", "part": M, "show_total": True, "section": "Slot 2"},
    {"key": "maint_slip_no", "label": "Maint. Slip No", "type": "alnum", "part": M},
]

# Scrap table. "Total Qty" and "Cumulative Qty" from the dictionary are not built yet (need a running total).
SCRAP = [
    {"key": "sr_no", "label": "Sr. No", "type": "auto_number", "part": T},
    {"key": "scrap_reason", "label": "Reason for Scrap", "type": "lookup", "master_ref": "list:scrap_reason", "part": T, "required": True},
    {"key": "qty_kg", "label": "Qty", "type": "number", "unit": "kg", "part": T, "required": True, "min": 0, "show_total": True},
]

SPECS = {
    "LDC-RBD": {
        "name": "Rod Breakdown", "process": "RBD", "machines": ["RBD-1", "RBD-2"],
        "forms": [
            ("F01", "Common", "header", {}, COMMON),
            ("F02", "Production Details", "header_table", {"min_rows": 3}, [
                {"key": "fat_content", "label": "Fat Content", "type": "number", "unit": "%", "part": H, "min": 0, "max": 100},
                {"key": "air_pressure_dancer", "label": "Air Pressure at dancer", "type": "number", "part": H},
                {"key": "air_pressure_coiler", "label": "Air Pressure at Coiler", "type": "number", "part": H},
                {"key": "cu_temper", "label": "Cu Hard / Annealed", "type": "lookup", "master_ref": "list:cu_temper", "part": H},
                {"key": "annealing_factor", "label": "Annealing Factor", "type": "number", "part": H},
                {"key": "line_speed", "label": "Line Speed", "type": "number", "unit": "m/s", "part": H},
                {"key": "coil_no", "label": "Coil No.", "type": "alnum", "part": T, "required": True},
                {"key": "net_weight_kg", "label": "Net Weight", "type": "number", "unit": "kg", "part": T, "required": True, "show_total": True},
                {"key": "cleaning", "label": "Cleaning", "type": "ok_notok", "part": T, "section": "Baskets Condition"},
                {"key": "pipe", "label": "Pipe", "type": "ok_notok", "part": T, "section": "Baskets Condition"},
                {"key": "colour", "label": "Colour", "type": "lookup", "master_ref": "list:colour", "part": T, "section": "Baskets Condition"},
                {"key": "roughness", "label": "Roughness", "type": "ok_notok", "part": T, "section": "Baskets Condition"},
                {"key": "basket_roll_no", "label": "Basket/Roll No", "type": "alnum", "part": T},
                {"key": "size_mm", "label": "Size", "type": "number", "unit": "mm", "part": T},
                {"key": "weight_kg", "label": "Wt.", "type": "number", "unit": "kg", "part": T, "show_total": True},
                {"key": "length_km", "label": "Length", "type": "number", "unit": "km", "part": T, "show_total": True},
                {"key": "diameter", "label": "Diameter", "type": "number", "unit": "mm", "part": T},
                {"key": "visual_surface", "label": "Visual Surface", "type": "ok_notok", "part": T},
                {"key": "winding", "label": "Winding", "type": "ok_notok", "part": T},
                {"key": "remarks", "label": "Remarks", "type": "text", "part": T},
            ]),
            ("F03", "Breakdown / Idle Time", "matrix", {"matrix_rows": DOWNTIME_ROWS}, [
                {"key": "idle", "label": "Idle", "type": "lookup", "master_ref": "list:idle_slot", "part": M},
                {"key": "time_from", "label": "From", "type": "time", "part": M, "required": True},
                {"key": "time_to", "label": "To", "type": "time", "part": M, "required": True},
                {"key": "hours", "label": "Hrs", "type": "duration", "formula": "duration(time_from, time_to)", "part": M, "show_total": True},
                {"key": "maint_slip_no", "label": "Maint. Slip No", "type": "alnum", "part": M},
            ]),
            ("F04", "Production Summary", "table", {"min_rows": 1}, [
                {"key": "size_mm", "label": "Size", "type": "number", "unit": "mm", "part": T, "required": True},
                {"key": "production_hrs", "label": "Production Hrs", "type": "number", "part": T, "min": 0, "max": 24, "show_total": True},
                {"key": "production_qty_kg", "label": "Production Qty", "type": "number", "unit": "kg", "part": T, "required": True, "show_total": True},
            ]),
            ("F05", "Footer & Sign-off", "header", {}, FOOTER),
        ],
    },
    "LDC-MWD": {
        "name": "Multi Wire Drawing", "process": "MWD", "machines": ["MWD-1", "MWD-2"],
        "forms": [
            ("F01", "Common", "header", {}, COMMON),
            ("F02", "Production Details", "header_table", {"min_rows": 3}, [
                {"key": "line_speed", "label": "Line Speed", "type": "number", "unit": "m/s", "part": H},
                {"key": "air_pressure_dancer", "label": "Air Pressure at Dancer", "type": "number", "part": H},
                {"key": "annealing_factor", "label": "Annealing Factor", "type": "number", "part": H},
                {"key": "fat_content", "label": "Fat Content", "type": "number", "unit": "%", "part": H, "min": 0, "max": 100},
                {"key": "coil_no_1", "label": "Coil No", "type": "alnum", "part": T, "required": True, "section": "Set 1"},
                {"key": "basket_no_1", "label": "Basket No", "type": "alnum", "part": T, "section": "Set 1"},
                {"key": "coil_no_2", "label": "Coil No", "type": "alnum", "part": T, "section": "Set 2"},
                {"key": "basket_no_2", "label": "Basket No", "type": "alnum", "part": T, "section": "Set 2"},
                {"key": "size_mm", "label": "Size", "type": "number", "unit": "mm", "part": T, "required": True},
                {"key": "roll_no", "label": "Roll No", "type": "alnum", "part": T},
                {"key": "kms", "label": "Kms", "type": "number", "unit": "km", "part": T, "show_total": True},
                {"key": "kgs", "label": "Kgs", "type": "number", "unit": "kg", "part": T, "required": True, "show_total": True},
                {"key": "surface_colour", "label": "Surface Colour", "type": "ok_notok", "part": T},
                {"key": "wires_remarks", "label": "No of Wires Remarks", "type": "text", "part": T},
            ]),
            ("F03", "Breakdown / Idle Time", "matrix", {"matrix_rows": DOWNTIME_ROWS}, DOWNTIME_TWO_SLOTS),
            ("F04", "Scrap Details", "table", {"min_rows": 1}, SCRAP),
            ("F05", "Production Summary", "table", {"min_rows": 1}, [
                {"key": "sr_no", "label": "Sr. No", "type": "auto_number", "part": T},
                {"key": "size_mm", "label": "Size", "type": "number", "unit": "mm", "part": T, "required": True},
                {"key": "production_hrs", "label": "Production Hrs", "type": "number", "part": T, "min": 0, "max": 24, "show_total": True},
                {"key": "production_qty_kg", "label": "Production Quantity", "type": "number", "unit": "kg", "part": T, "required": True, "show_total": True},
            ]),
            ("F06", "Footer & Sign-off", "header", {}, FOOTER),
        ],
    },
    "LDC-BUN": {
        "name": "Bunching", "process": "BUN", "machines": ["BUN-1", "BUN-2"],
        "forms": [
            ("F01", "Common", "header", {}, COMMON),
            ("F02", "Production Details", "table", {"min_rows": 3}, [
                {"key": "po_size_mm", "label": "Size", "type": "number", "unit": "mm", "part": T, "section": "Pay-off Details"},
                {"key": "po_roll_no", "label": "Pay-off Roll No.", "type": "alnum", "part": T, "required": True, "section": "Pay-off Details"},
                {"key": "po_date", "label": "Date", "type": "date", "part": T, "section": "Pay-off Details"},
                {"key": "po_shift", "label": "Shift", "type": "lookup", "master_ref": "shifts", "part": T, "section": "Pay-off Details"},
                {"key": "po_mwd_machine", "label": "MWD M/c No", "type": "lookup", "master_ref": "machines", "part": T, "section": "Pay-off Details"},
                {"key": "po_kms", "label": "Kms", "type": "number", "unit": "km", "part": T, "show_total": True, "section": "Pay-off Details"},
                {"key": "po_joints", "label": "Joints Details", "type": "text", "part": T, "section": "Pay-off Details"},
                {"key": "tu_size_mm", "label": "Size", "type": "number", "unit": "mm", "part": T, "section": "Take-up (T/UP) Details"},
                {"key": "tu_roll_no", "label": "T/UP Roll No", "type": "alnum", "part": T, "required": True, "section": "Take-up (T/UP) Details"},
                {"key": "tu_kms", "label": "Kms", "type": "number", "unit": "km", "part": T, "show_total": True, "section": "Take-up (T/UP) Details"},
                {"key": "tu_joints", "label": "Joints Details", "type": "text", "part": T, "section": "Take-up (T/UP) Details"},
                {"key": "tu_ok", "label": "OK/Not OK", "type": "ok_notok", "part": T, "section": "Take-up (T/UP) Details"},
            ]),
            ("F03", "Breakdown / Idle Time", "matrix", {"matrix_rows": DOWNTIME_ROWS}, DOWNTIME_TWO_SLOTS),
            ("F04", "Production Summary", "table", {"min_rows": 1}, [
                {"key": "sr_no", "label": "Sr. No", "type": "auto_number", "part": T},
                {"key": "sap_code", "label": "SAP Code", "type": "alnum", "part": T},
                {"key": "die_size", "label": "Die Size", "type": "number", "unit": "mm", "part": T},
                {"key": "gear", "label": "Gear", "type": "number", "part": T},
                {"key": "lay_length_mm", "label": "Lay Length", "type": "number", "unit": "mm", "part": T},
                {"key": "production_hrs", "label": "Production Hrs", "type": "number", "part": T, "min": 0, "max": 24, "show_total": True},
                {"key": "production_qty_km", "label": "Production Qty", "type": "number", "unit": "km", "part": T, "required": True, "show_total": True},
            ]),
            ("F05", "Scrap Details", "table", {"min_rows": 1}, SCRAP),
            ("F06", "Footer & Sign-off", "header", {}, FOOTER),
        ],
    },
}


def main():
    base, user, password, code = sys.argv[1:5]
    publish = "--publish" in sys.argv
    spec = SPECS[code]
    op = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def call(method, path, body=None):
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(base + path, data=data, method=method,
                                     headers={"Content-Type": "application/json", "X-Requested-With": "build-script"})
        try:
            with op.open(req) as r:
                raw = r.read()
                return json.loads(raw) if raw else None
        except urllib.error.HTTPError as e:
            sys.exit(f"{method} {path} failed: {e.code} {e.read().decode()}")

    call("POST", "/api/auth/login", {"username": user, "password": password})
    plant = [p for p in call("GET", "/api/masters/plants") if p["code"] == "LDC"][0]
    found = [l for l in call("GET", "/api/defs/logsheets?include_inactive=true") if l["code"] == code]
    if found:
        ls = call("GET", f"/api/defs/logsheets/{found[0]['id']}")
    else:
        ls = call("POST", "/api/defs/logsheets", {"code": code, "name": spec["name"], "plant_id": plant["id"], "process": spec["process"], "frequency": "shift"})
        print("created", code)
    vid = ls["draft_version_id"]
    if not vid:
        sys.exit(f"{code} has no draft. Start a new revision in the app first.")

    forms = {f["code"]: f for f in call("GET", f"/api/defs/versions/{vid}")["forms"]}
    for fcode, name, layout, extra, items in spec["forms"]:
        body = {"code": fcode, "name": name, "layout": layout, "matrix_rows": extra.get("matrix_rows", []), "min_rows": extra.get("min_rows", 0)}
        f = call("PUT", f"/api/defs/forms/{forms[fcode]['id']}", body) if fcode in forms else call("POST", f"/api/defs/versions/{vid}/forms", body)
        have = {x["key"]: x["id"] for x in f["fields"]}
        for it in items:
            fb = {"part": H, **it}
            if it["key"] in have:
                call("PUT", f"/api/defs/fields/{have[it['key']]}", fb)
            else:
                call("POST", f"/api/defs/forms/{f['id']}/fields", fb)

    machines = [m["id"] for m in call("GET", f"/api/masters/machines?plant_id={plant['id']}") if m["code"] in spec["machines"]]
    call("PUT", f"/api/defs/logsheets/{ls['id']}/machines", {"machine_ids": machines})

    issues = call("GET", f"/api/defs/versions/{vid}/check")["issues"]
    v = call("GET", f"/api/defs/versions/{vid}")
    print(code, "draft Rev", v["rev"], [(f["code"], f["name"], len(f["fields"])) for f in v["forms"]])
    print("machines:", spec["machines"], "| issues:", issues or "none")
    if publish and not issues:
        v = call("POST", f"/api/defs/versions/{vid}/publish")
        print("published Rev", v["rev"])


if __name__ == "__main__":
    main()

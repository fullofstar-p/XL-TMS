#!/usr/bin/env python3
"""Convert OLE2 .xls files (disguised as .xlsx) into clean UTF-8 CSVs for the Go importer."""
import csv
import os
import sys
from datetime import datetime
import xlrd

OLE2_MAGIC = b"\xd0\xcf\x11\xe0"


def format_cell(wb, cell):
    if cell.ctype == xlrd.XL_CELL_EMPTY or cell.ctype == xlrd.XL_CELL_BLANK:
        return ""
    if cell.ctype == xlrd.XL_CELL_DATE:
        try:
            dt = xlrd.xldate_as_datetime(cell.value, wb.datemode)
            return dt.strftime("%Y-%m-%d %H:%M:%S")
        except Exception:
            return str(cell.value)
    if cell.ctype == xlrd.XL_CELL_NUMBER:
        v = cell.value
        if v == int(v):
            return str(int(v))
        return f"{v:.8f}".rstrip("0").rstrip(".")
    return str(cell.value).strip()


def convert_all(track_dir, out_dir):
    os.makedirs(out_dir, exist_ok=True)
    converted = 0
    for root, _, files in os.walk(track_dir):
        for fname in sorted(files):
            if not fname.lower().endswith((".xlsx", ".xls")):
                continue
            fpath = os.path.join(root, fname)
            with open(fpath, "rb") as f:
                head = f.read(4)
            if head != OLE2_MAGIC:
                continue
            fleet = os.path.basename(root)
            stem = os.path.splitext(fname)[0]
            fleet_out = os.path.join(out_dir, fleet)
            os.makedirs(fleet_out, exist_ok=True)
            csv_path = os.path.join(fleet_out, f"{stem}.csv")
            wb = xlrd.open_workbook(fpath, logfile=open(os.devnull, "w"))
            sh = wb.sheet_by_index(0)
            with open(csv_path, "w", newline="", encoding="utf-8") as cf:
                writer = csv.writer(cf)
                for r in range(sh.nrows):
                    row = [format_cell(wb, sh.cell(r, c)) for c in range(sh.ncols)]
                    writer.writerow(row)
            converted += 1
            print(f"[XLS->CSV] {fleet}/{fname} -> {sh.nrows - 1} rows")
    print(f"Converted {converted} OLE2 .xls files.")


if __name__ == "__main__":
    if len(sys.argv) < 3:
        print("Usage: convert_xls.py <track_dir> <out_dir>")
        sys.exit(1)
    convert_all(sys.argv[1], sys.argv[2])

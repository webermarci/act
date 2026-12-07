import csv
import json
from pathlib import Path


def read_json(path):
    return json.loads(Path(path).read_text(encoding="utf-8"))


def write_json(path, value):
    path = Path(path)
    temporary = path.with_suffix(".tmp")
    temporary.write_text(
        json.dumps(value, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
    )
    temporary.replace(path)


def read_inventory(path):
    with Path(path).open(encoding="utf-8-sig", newline="") as file:
        reader = csv.DictReader(file)
        if reader.fieldnames != ["category", "item", "quantity"]:
            raise ValueError("Expected CSV columns category,item,quantity")

        rows = []
        for row in reader:
            if None in row or any(value is None for value in row.values()):
                raise ValueError(f"Invalid CSV row {reader.line_num}")

            category = row["category"].strip()
            item = row["item"].strip()
            quantity = int(row["quantity"])
            if not category or not item or quantity < 0:
                raise ValueError(f"Invalid inventory row {reader.line_num}")

            rows.append({"category": category, "item": item, "quantity": quantity})

    if not rows:
        raise ValueError("Inventory must contain at least one row")

    return rows

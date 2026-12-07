from pathlib import Path
from shutil import copyfile

from common import read_inventory, write_json

source = Path("input/task/inventory.csv")
rows = read_inventory(source)

copyfile(source, "output/inventory.csv")
write_json("metadata.json", {"processed_rows": len(rows)})
print(f"Checked {len(rows)} inventory rows.", flush=True)

"""Render measured rows from the single-service jobs, including blocked stages."""
import json
from pathlib import Path

review = Path(__file__).resolve().parent
print("| Service | Clone | Build | Jar | Dependencies | Boot | Ready (HTTP) | First failure |")
print("|---|---|---|---|---|---|---|---|")
for path in sorted(review.glob("*.json")):
    row = json.loads(path.read_text())
    if "remapped" not in row:
        continue
    values = [row[k] for k in ("service", "clone", "build", "jar", "dependencies", "boot", "ready", "error")]
    print("| " + " | ".join(str(v).replace("|","\\|") or "—" for v in values) + " |")

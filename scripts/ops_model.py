"""Pure infrastructure dashboard calculations; no host mutation."""
import math


def forecast(monthly, published, occupied, budget, target):
    """Linear disk-only scenario, explicitly not measured search capacity."""
    values = (monthly, published, occupied, budget, target)
    if any(type(v) is not int or v < 0 or v > 10**15 for v in values):
        raise ValueError("invalid scenario")
    if monthly < 1 or target < 1 or budget < 1:
        raise ValueError("missing scenario")
    result = {"monthly_rub": monthly, "target_documents": target,
              "disk_budget_bytes": budget, "disk_only": True,
              "production_approved": False, "bytes_per_document": None,
              "projected_bytes": None, "disk_document_ceiling": None,
              "monthly_rub_per_1000_published": None}
    if published and occupied:
        result.update(bytes_per_document=occupied / published,
                      projected_bytes=(occupied * target + published - 1) // published,
                      disk_document_ceiling=budget * published // occupied,
                      monthly_rub_per_1000_published=monthly * 1000 / published)
    return result

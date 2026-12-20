"""Parser presensi suara guru (plans/31 §8.2–§8.3) — pure logic, tanpa DB/STT.

Input: transkrip STT + roster siswa kelas (full_name, preferred_name, id).
Output: usulan perubahan presensi + ambiguitas + konflik + nama tak dikenal.
Semua keputusan akhir tetap di layar review guru (tidak ada auto-apply).
"""
from __future__ import annotations

import re
import unicodedata
from difflib import SequenceMatcher
from typing import Any

VALID_STATUSES = ("hadir", "terlambat", "sakit", "izin", "alpa")

DEFAULT_LEXICON: dict[str, list[str]] = {
    "sakit": ["sakit", "demam", "flu", "masuk angin", "opname"],
    "izin": ["izin", "permisi", "dispensasi", "acara keluarga"],
    "alpa": ["alpa", "tidak hadir", "tidak masuk", "bolos", "tanpa keterangan"],
    "terlambat": ["terlambat", "telat"],
    "hadir": ["hadir", "masuk", "datang"],
}

HONORIFICS = {
    "pak", "bapak", "bu", "ibu", "sdr", "sdri", "saudara", "saudari",
    "kak", "kakak", "mas", "mbak", "dik", "adik",
}
NAME_FILLERS = HONORIFICS | {"siswa", "siswi", "anak", "nomor", "no"}
COLLECTIVE_WORDS = {"semua", "semuanya", "sisanya", "sisa", "selebihnya", "lainnya"}
NOTE_FILLER_PREFIX = ("karena ", "krn ", "gara-gara ", "gara gara ", "alasan ", "dengan ")
STATUS_CONJ = re.compile(r"\s+(?:dan|sama|dengan|serta)\s+")
NAME_SPLIT = re.compile(r"\s+(?:dan|sama|dengan|serta)\s+|\s*&\s*")
SENTENCE_SPLIT = re.compile(r"[.;\n]+|\s+(?:lalu|kemudian|terus|selanjutnya)\s+", re.I)


def normalize_text(text: str | None) -> str:
    raw = unicodedata.normalize("NFKD", str(text or ""))
    raw = raw.encode("ascii", "ignore").decode("ascii").lower()
    raw = re.sub(r"[^a-z0-9\s]", " ", raw)
    return re.sub(r"\s+", " ", raw).strip()


def _lexicon_pairs(lexicon: dict[str, list[str]] | None) -> list[tuple[str, str]]:
    source = lexicon if isinstance(lexicon, dict) and lexicon else DEFAULT_LEXICON
    pairs: list[tuple[str, str]] = []
    seen: set[str] = set()
    items: list[tuple[str, str]] = []
    for status, words in source.items():
        st = str(status).strip().lower()
        if st not in VALID_STATUSES:
            continue
        if isinstance(words, str):
            words = [words]
        for word in words or []:
            phrase = normalize_text(str(word))
            if phrase and phrase not in seen:
                seen.add(phrase)
                items.append((phrase, st))
    # frasa lebih panjang dicek lebih dulu; pencarian tetap memilih posisi paling awal
    items.sort(key=lambda x: (-len(x[0].split()), -len(x[0]), x[1]))
    for phrase, st in items:
        pairs.append((phrase, st))
    return pairs or [(normalize_text(w), s) for s, ws in DEFAULT_LEXICON.items() for w in ws]


def _find_status(text_norm: str, pairs: list[tuple[str, str]]) -> dict | None:
    best = None
    for phrase, status in pairs:
        m = re.search(r"(?<![a-z0-9])" + re.escape(phrase) + r"(?![a-z0-9])", text_norm)
        if not m:
            continue
        key = (m.start(), -len(phrase))
        if best is None or key < best[0]:
            best = (key, m.start(), m.end(), status, phrase)
    if best is None:
        return None
    return {"start": best[1], "end": best[2], "status": best[3], "phrase": best[4]}


def _mention_tokens(mention: str) -> list[str]:
    tokens = normalize_text(mention).split()
    while tokens and tokens[0] in NAME_FILLERS:
        tokens.pop(0)
    return tokens


def _split_mentions(text: str) -> list[str]:
    norm = normalize_text(text)
    if not norm:
        return []
    out: list[str] = []
    for part in NAME_SPLIT.split(norm):
        tokens = part.split()
        while tokens and tokens[0] in NAME_FILLERS:
            tokens.pop(0)
        if tokens:
            out.append(" ".join(tokens))
    return out


def _name_variants(student: dict) -> list[str]:
    variants: list[str] = []
    for raw in (student.get("full_name"), student.get("preferred_name")):
        norm = normalize_text(raw)
        if norm:
            variants.append(norm)
    return variants


def _score_mention(tokens: list[str], student: dict) -> float:
    if not tokens:
        return 0.0
    mention_compact = "".join(tokens)
    best = 0.0
    for name in _name_variants(student):
        nt = name.split()
        if not nt:
            continue
        name_compact = "".join(nt)
        if mention_compact == name_compact:
            return 1.0
        if all(tok in nt for tok in tokens):
            best = max(best, 1.0)
            continue
        token_scores = [max(SequenceMatcher(None, tok, cand).ratio() for cand in nt) for tok in tokens]
        token_avg = sum(token_scores) / len(token_scores)
        compact_ratio = SequenceMatcher(None, mention_compact, name_compact).ratio()
        score = max(token_avg, 0.45 * token_avg + 0.55 * compact_ratio)
        best = max(best, score)
    return round(best, 4)


def _match_mention(
    mention: str, roster: list[dict], min_score: float, margin: float
) -> dict:
    tokens = _mention_tokens(mention)
    if not tokens:
        return {"kind": "ignored", "mention": mention}
    scored: list[tuple[float, dict]] = []
    for student in roster:
        sc = _score_mention(tokens, student)
        if sc > 0:
            scored.append((sc, student))
    scored.sort(key=lambda x: (-x[0], str(x[1].get("full_name") or ""), str(x[1].get("id") or "")))
    if not scored or scored[0][0] < min_score:
        return {"kind": "unrecognized", "mention": mention}
    top = scored[0][0]
    close = [x for x in scored if top - x[0] < margin]
    if len(close) > 1:
        candidates = [
            {
                "studentId": str(st["id"]),
                "studentName": str(st.get("full_name") or ""),
                "score": round(sc, 3),
            }
            for sc, st in scored
            if top - sc < margin
        ][:5]
        return {"kind": "ambiguous", "mention": mention, "score": top, "candidates": candidates}
    return {"kind": "matched", "student": scored[0][1], "score": top}


def _clean_note(suffix: str) -> str | None:
    note = normalize_text(suffix)
    if not note:
        return None
    changed = True
    while changed:
        changed = False
        for prefix in NOTE_FILLER_PREFIX:
            if note.startswith(prefix):
                note = note[len(prefix):].strip()
                changed = True
    if not note or note in {"ya", "dong", "nih", "sih", "kok", "deh"}:
        return None
    return note[:180] or None


def _split_multi_status_part(part: str, pairs: list[tuple[str, str]]) -> list[str]:
    """'budi sakit dan siti izin' → dua bagian; 'budi dan andi sakit' tetap satu."""
    pieces = STATUS_CONJ.split(part)
    if len(pieces) <= 1:
        return [part]
    if _find_status(part, pairs) is None:
        return [part]
    # split hanya jika sisi kiri berstatus DAN ada sisi kanan berstatus
    out: list[str] = []
    buf: list[str] = []
    for idx, piece in enumerate(pieces):
        piece = piece.strip()
        if not piece:
            continue
        if buf and _find_status(" ".join(buf), pairs) is None:
            buf.append(piece)
            continue
        if _find_status(piece, pairs) is not None:
            if buf and _find_status(" ".join(buf), pairs) is not None:
                out.append(" ".join(buf))
                buf = [piece]
            else:
                buf.append(piece)
        else:
            buf.append(piece)
    if buf:
        out.append(" ".join(buf))
    return out or [part]


def parse_attendance_transcript(
    transcript: str | None,
    roster: list[dict[str, Any]],
    *,
    min_score: float = 0.72,
    margin: float = 0.08,
    lexicon: dict[str, list[str]] | None = None,
    language: str = "id-ID",
) -> dict[str, Any]:
    """Parse ucapan guru menjadi usulan presensi terstruktur (review-first)."""
    pairs = _lexicon_pairs(lexicon)
    explicit: dict[str, dict] = {}
    baseline: dict[str, dict] = {}
    conflicts: dict[str, dict] = {}
    ambiguous: list[dict] = []
    unrecognized: list[str] = []
    ignored: list[str] = []
    seen_unrecognized: set[str] = set()
    seen_ignored: set[str] = set()

    def add_unrecognized(mention: str) -> None:
        key = normalize_text(mention)
        if key and key not in seen_unrecognized:
            seen_unrecognized.add(key)
            unrecognized.append(mention)

    def add_ignored(text: str) -> None:
        key = normalize_text(text)
        if key and key not in seen_ignored:
            seen_ignored.add(key)
            ignored.append(text)

    def record_exception(mention: str) -> set[str]:
        """Kembalikan studentId yang dikecualikan; catat ambigu/tak dikenal."""
        m = _match_mention(mention, roster, min_score, margin)
        if m["kind"] == "matched":
            return {str(m["student"]["id"])}
        if m["kind"] == "ambiguous":
            # exception ambigu: jangan tebak; catat sebagai ambiguous (status None berarti hanya pengecualian)
            ambiguous.append({
                "mention": mention,
                "sourceText": mention,
                "status": None,
                "note": None,
                "candidates": m["candidates"],
                "exceptionOnly": True,
            })
        elif m["kind"] == "unrecognized":
            add_unrecognized(mention)
        return set()

    def record_assignment(
        mention: str, status: str, note: str | None, source_text: str
    ) -> None:
        m = _match_mention(mention, roster, min_score, margin)
        if m["kind"] == "ignored":
            return
        if m["kind"] == "unrecognized":
            add_unrecognized(mention)
            return
        if m["kind"] == "ambiguous":
            ambiguous.append({
                "mention": mention,
                "sourceText": source_text,
                "status": status,
                "note": note,
                "candidates": m["candidates"],
                "exceptionOnly": False,
            })
            return
        student = m["student"]
        sid = str(student["id"])
        sname = str(student.get("full_name") or "")
        item = {
            "studentId": sid, "studentName": sname, "status": status,
            "note": note, "confidence": round(float(m["score"]), 2), "sourceText": source_text,
        }
        opt = {"status": status, "note": note, "sourceText": source_text}
        if sid in conflicts:
            opts = conflicts[sid]["options"]
            if not any(o["status"] == status and (o.get("note") or "") == (note or "") for o in opts):
                opts.append(opt)
            return
        existing = explicit.get(sid)
        if existing is not None:
            if existing["status"] == status and (existing.get("note") or "") == (note or ""):
                return
            conflicts[sid] = {
                "studentId": sid, "studentName": sname,
                "options": [
                    {"status": existing["status"], "note": existing.get("note"), "sourceText": existing["sourceText"]},
                    opt,
                ],
            }
            explicit.pop(sid, None)
            baseline.pop(sid, None)
            return
        explicit[sid] = item
        baseline.pop(sid, None)

    def apply_collective(
        mentions: list[str], status: str, note: str | None, suffix: str, source_text: str
    ) -> None:
        tokens = {tok for m in mentions for tok in m.split()}
        only_unassigned = bool(tokens & {"sisanya", "sisa", "selebihnya", "lainnya"})
        excluded: set[str] = set()
        if "kecuali" in suffix:
            _, _, exc_text = suffix.partition("kecuali")
            for em in _split_mentions(exc_text):
                excluded |= record_exception(em)
        else:
            note = _clean_note(suffix) if suffix else None
        for student in roster:
            sid = str(student["id"])
            if sid in explicit or sid in excluded:
                continue
            if only_unassigned and sid in baseline:
                continue
            baseline[sid] = {
                "studentId": sid, "studentName": str(student.get("full_name") or ""),
                "status": status, "note": note, "confidence": 1.0, "sourceText": source_text,
            }

    raw_text = str(transcript or "").strip()
    for sentence in SENTENCE_SPLIT.split(raw_text):
        raw_parts = [p for p in sentence.split(",") if normalize_text(p)]
        parts: list[str] = []
        for rp in raw_parts:
            norm_part = normalize_text(rp)
            if not norm_part:
                continue
            # split multi-status conjunction (jika kedua sisi punya status)
            pieces = STATUS_CONJ.split(norm_part)
            if len(pieces) > 1 and _find_status(norm_part, pairs):
                left_status = _find_status(pieces[0], pairs)
                right_has = any(_find_status(p, pairs) for p in pieces[1:])
                if left_status and right_has:
                    for pc in pieces:
                        if pc.strip():
                            parts.append(pc.strip())
                    continue
            parts.append(norm_part)

        pending: list[str] = []
        for part in parts:
            match = _find_status(part, pairs)
            if match is None:
                names = _split_mentions(part)
                if names:
                    pending.extend(names)
                else:
                    add_ignored(part)
                continue
            prefix = part[:match["start"]].strip()
            suffix = part[match["end"]:].strip()
            status = match["status"]
            mentions = _split_mentions(prefix)
            names = pending + mentions
            pending = []
            collective = any(
                tok in COLLECTIVE_WORDS for m in names for tok in m.split()
            ) or ("kecuali" in suffix and any(tok in {"semua", "semuanya"} for m in names for tok in m.split()))
            if collective:
                apply_collective(names, status, None, suffix, part)
                continue
            if not names:
                add_ignored(part)
                continue
            note = _clean_note(suffix) if suffix else None
            for mention in names:
                record_assignment(mention, status, note, part)
        if pending:
            for p in pending:
                add_ignored(f"{p} (tanpa status)")

    order = {str(st["id"]): idx for idx, st in enumerate(roster)}
    merged = {**baseline, **explicit}
    proposals = [merged[sid] for sid in sorted(merged, key=lambda s: order.get(s, 9999))]
    conflict_list = sorted(conflicts.values(), key=lambda c: order.get(str(c["studentId"]), 9999))
    return {
        "transcript": raw_text,
        "language": language,
        "proposals": proposals,
        "ambiguous": ambiguous,
        "conflicts": conflict_list,
        "unrecognized": unrecognized,
        "ignored": ignored,
    }

#!/usr/bin/env python3
"""Generate the SYNTHETIC test set and training set. No real person's data is used.

    python gen_data.py --out data

Name, street and town pools are split by index parity: the test set draws only from even
indices and the training set only from odd ones, and the two use different templates.
"""
import argparse, json, os, random, re, sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import templates_test

SI_FIRST = ["නිමල්", "සුනිල්", "කමලා", "චමිලා", "ප්‍රසන්න", "ඉෂාරා", "දිනේෂ්", "තරංගා", "නදීකා", "රුවන්", "අනුරාධා", "සමන්ති", "ලසන්ත", "මාලිනී", "චාමර", "සංජීව"]
SI_LAST = ["පෙරේරා", "සිල්වා", "ප්‍රනාන්දු", "ජයසිංහ", "විජේසේකර", "ගුණවර්ධන", "රත්නායක", "දිසානායක", "බණ්ඩාර", "හේරත්", "කරුණාරත්න", "ජයවර්ධන"]
SI_FIRST_L = ["Nimal", "Sunil", "Kamala", "Chamila", "Prasanna", "Ishara", "Dinesh", "Tharanga", "Nadeeka", "Ruwan", "Anuradha", "Samanthi", "Lasantha", "Malini", "Chamara", "Sanjeewa"]
SI_LAST_L = ["Perera", "Silva", "Fernando", "Jayasinghe", "Wijesekara", "Gunawardena", "Ratnayake", "Dissanayake", "Bandara", "Herath", "Karunaratne", "Jayawardena"]
TA_FIRST = ["குமார்", "சிவா", "ரமேஷ்", "கலா", "லதா", "பிரியா", "அருண்", "செல்வி", "மதன்", "நிலானி", "சந்திரன்", "விஜய்"]
TA_LAST = ["சிவராசா", "நாகலிங்கம்", "பாலசுப்ரமணியம்", "கணேசன்", "ராஜேந்திரன்", "யோகநாதன்", "சண்முகம்", "மகேந்திரன்"]
TA_FIRST_L = ["Kumar", "Siva", "Ramesh", "Kala", "Latha", "Priya", "Arun", "Selvi", "Mathan", "Nilani", "Chandran", "Vijay"]
TA_LAST_L = ["Sivarasa", "Nagalingam", "Balasubramaniam", "Ganeshan", "Rajendran", "Yoganathan", "Shanmugam", "Mahendran"]

TOWNS = {  # (en, si, ta)
    "en": ["Colombo", "Kandy", "Galle", "Matara", "Jaffna", "Kurunegala", "Gampaha", "Batticaloa", "Negombo", "Badulla", "Ratnapura", "Trincomalee"],
    "si": ["කොළඹ", "මහනුවර", "ගාල්ල", "මාතර", "යාපනය", "කුරුණෑගල", "ගම්පහ", "මඩකලපුව", "මීගමුව", "බදුල්ල", "රත්නපුර", "ත්‍රිකුණාමලය"],
    "ta": ["கொழும்பு", "கண்டி", "காலி", "மாத்தறை", "யாழ்ப்பாணம்", "குருணாகலை", "கம்பஹா", "மட்டக்களப்பு", "நீர்கொழும்பு", "பதுளை", "இரத்தினபுரி", "திருகோணமலை"],
}
TOWNS_SINGLISH = ["Colombo", "Kandy", "Galle", "Matara", "Jaffna", "Kurunegala", "Gampaha", "Batticaloa", "Negombo", "Badulla", "Ratnapura", "Trincomalee"]
STREETS = {
    "en": ["Temple Road", "Lake Road", "Main Street", "Station Road", "Church Road", "School Lane", "Hill Street", "Beach Road", "Mill Road", "Park Avenue"],
    "si": ["පන්සල් පාර", "වැව පාර", "ප්‍රධාන වීදිය", "ස්ථාන පාර", "පල්ලි පාර", "පාසල් පටුන", "කඳු පාර", "වෙරළ පාර", "ඇලේ පාර", "උද්‍යාන මාවත"],
    "ta": ["கோவில் வீதி", "குளக்கரை வீதி", "பிரதான வீதி", "ஸ்டேஷன் வீதி", "தேவாலய வீதி", "பள்ளி ஒழுங்கை", "மலை வீதி", "கடற்கரை வீதி", "ஆலை வீதி", "பூங்கா வீதி"],
    "singlish": ["Pansala Road", "Wewa Road", "Pradhana Weediya", "Station Road", "Palliya Road", "Pasala Lane", "Kanda Road", "Weraला Road".replace("ला", "la"), "Ela Road", "Uyana Mawatha"],
}
MONTHS = {
    "en": ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"],
    "si": ["ජනවාරි", "පෙබරවාරි", "මාර්තු", "අප්‍රේල්", "මැයි", "ජූනි", "ජූලි", "අගෝස්තු", "සැප්තැම්බර්", "ඔක්තෝබර්", "නොවැම්බර්", "දෙසැම්බර්"],
    "ta": ["ஜனவரி", "பிப்ரவரி", "மார்ச்", "ஏப்ரல்", "மே", "ஜூன்", "ஜூலை", "ஆகஸ்ட்", "செப்டம்பர்", "அக்டோபர்", "நவம்பர்", "டிசம்பர்"],
}
LANGS = ["en", "si", "ta", "singlish", "tanglish"]
SENSITIVE = ["PERSON", "ADDRESS", "DOB", "NIC", "PHONE", "PASSPORT", "TIN", "BANK", "EXAM", "VEHICLE"]


def pick(rng, seq, parity):
    items = [x for i, x in enumerate(seq) if i % 2 == parity]
    return rng.choice(items)


def digits(rng, n):
    return "".join(rng.choice("0123456789") for _ in range(n))


class Filler:
    def __init__(self, rng, lang, parity):
        self.r, self.lang, self.p = rng, lang, parity

    def script(self):  # script used for names / addresses in this message
        if self.lang == "tanglish":
            return self.r.choice(["ta", "en"])
        return {"singlish": "en"}.get(self.lang, self.lang)

    def PERSON(self):
        s, r, p = self.script(), self.r, self.p
        if s == "si":
            f, l = pick(r, SI_FIRST, p), pick(r, SI_LAST, p)
        elif s == "ta":
            f, l = pick(r, TA_FIRST, p), pick(r, TA_LAST, p)
        elif self.lang == "tanglish":
            f, l = pick(r, TA_FIRST_L, p), pick(r, TA_LAST_L, p)
        else:
            f, l = pick(r, SI_FIRST_L + TA_FIRST_L, p), pick(r, SI_LAST_L + TA_LAST_L, p)
        return f"{f} {l}" if r.random() < 0.8 else f

    def ADDRESS(self):
        s, r, p = self.script(), self.r, self.p
        key = "singlish" if self.lang == "singlish" else s
        street = pick(r, STREETS[key], p)
        town = pick(r, TOWNS[s if s in TOWNS else "en"], p)
        no = r.randint(1, 480)
        pre = {"si": "අංක", "ta": "எண்"}.get(s, "No.")
        return f"{pre} {no}, {street}, {town}" if r.random() < 0.85 else f"{pre} {no}, {street}"

    def _date(self, nominal_year=None):
        r = self.r
        y = nominal_year or r.randint(1958, 2007)
        m, d = r.randint(1, 12), r.randint(1, 28)
        lang = self.lang
        f = r.randint(0, 2)
        if f == 0:
            return f"{y}-{m:02d}-{d:02d}"
        if f == 1:
            return f"{d:02d}/{m:02d}/{y}"
        if lang in ("si",):
            return f"{y} {MONTHS['si'][m-1]} {d}"
        if lang == "ta":
            return f"{d} {MONTHS['ta'][m-1]} {y}"
        if lang == "singlish":
            return f"{y} {MONTHS['en'][m-1].lower()} {d}"
        return f"{d} {MONTHS['en'][m-1]} {y}"

    def DOB(self):
        return self._date()

    def DATE(self):
        return self._date(self.r.randint(2024, 2027))

    def NIC(self):
        r = self.r
        yy = r.randint(55, 99)
        day = r.randint(1, 365) + (500 if r.random() < 0.5 else 0)
        if r.random() < 0.5:
            return f"{yy}{day:03d}{digits(r,4)}{r.choice('Vv')}"
        year = r.randint(1960, 2005)
        return f"{year}{day:03d}{digits(r,5)}"

    def PHONE(self):
        r = self.r
        op, rest = f"7{r.choice('0125678')}", digits(r, 7)
        f = r.randint(0, 3)
        if f == 0:
            return f"0{op}{rest}"
        if f == 1:
            return f"0{op} {rest[:3]} {rest[3:]}"
        if f == 2:
            return f"+94{op}{rest}"
        return f"0{op}-{rest[:3]}-{rest[3:]}"

    def PASSPORT(self):
        return self.r.choice("NMLP") + digits(self.r, 7)

    def TIN(self):
        return digits(self.r, 9)

    def BANK(self):
        return digits(self.r, self.r.randint(10, 14))

    def EXAM(self):
        return digits(self.r, 7)

    def VEHICLE(self):
        r = self.r
        L = "ABCDEFGHJKLMNPRSTUVWXY"
        plate = f"{''.join(r.choice(L) for _ in range(r.choice([2, 3])))}-{digits(r,4)}"
        return f"{r.choice(['WP','CP','SP','NW'])} {plate}" if r.random() < 0.4 else plate

    def PRICE(self):
        r = self.r
        amt = f"{r.randint(5, 900) * 50:,}"
        pre = {"si": "රු.", "ta": "ரூ."}.get(self.lang, "Rs.")
        return f"{pre} {amt}" + (".00" if r.random() < 0.4 else "")

    def TICKET(self):
        return self.r.choice([f"TKT-{digits(self.r,5)}", f"#{digits(self.r,6)}", f"CS{digits(self.r,7)}"])

    def REF(self):
        return f"REF/{self.r.randint(2024,2026)}/{digits(self.r,5)}"

    def TIME(self):
        return f"{self.r.randint(8,11)}.{self.r.choice(['00','30','15'])} am"

    def PLACE(self):
        s = self.script()
        return pick(self.r, TOWNS[s if s in TOWNS else "en"], self.p)

    def NUM(self):
        return str(self.r.randint(2, 9))


SLOT = re.compile(r"\{([A-Z]+)\}")


def fill(template, filler):
    out, spans, pos, last = [], [], 0, 0
    for m in SLOT.finditer(template):
        out.append(template[last:m.start()])
        pos = sum(len(x) for x in out)
        val = getattr(filler, m.group(1))()
        out.append(val)
        if m.group(1) in SENSITIVE:
            spans.append({"start": pos, "end": pos + len(val), "type": m.group(1), "text": val})
        last = m.end()
    out.append(template[last:])
    return "".join(out), spans


def build(pos_t, neg_t, n_pos, n_neg, seed, parity, prefix):
    rng = random.Random(seed)
    rows, seen = [], set()
    for lang in LANGS:
        for label, bank, n in (("pos", pos_t[lang], n_pos), ("neg", neg_t[lang], n_neg)):
            made, tries = 0, 0
            while made < n and tries < n * 50:
                tries += 1
                t = bank[made % len(bank)] if tries < n * 2 else rng.choice(bank)
                text, spans = fill(t, Filler(rng, lang, parity))
                if text in seen:
                    continue
                seen.add(text)
                rows.append({"id": f"{prefix}-{len(rows):05d}", "lang": lang, "text": text, "spans": spans,
                             "contains_pii": bool(spans), "synthetic": True})
                made += 1
    return rows


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default="data")
    ap.add_argument("--train-per-class", type=int, default=700)
    a = ap.parse_args()
    os.makedirs(a.out, exist_ok=True)
    test = build(templates_test.POS, templates_test.NEG, 30, 30, 20261209, 0, "test")
    with open(os.path.join(a.out, "test.jsonl"), "w", encoding="utf8") as f:
        for r in test:
            f.write(json.dumps(r, ensure_ascii=False) + "\n")
    pos, neg = {}, {}
    for mod in ("templates_train_si_ta", "templates_train_en_mix"):
        m = __import__(mod)
        pos.update(m.POS)
        neg.update(m.NEG)
    train = build(pos, neg, a.train_per_class, a.train_per_class, 77, 1, "train")
    with open(os.path.join(a.out, "train.jsonl"), "w", encoding="utf8") as f:
        for r in train:
            f.write(json.dumps(r, ensure_ascii=False) + "\n")
    print(f"test {len(test)} ({sum(r['contains_pii'] for r in test)} with PII), train {len(train)}")


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Fill a preview instance with invented meals, workouts and body values: demo.py http://127.0.0.1:8080 [de]

The names are English, or German with "de". Where the instance asks for a login, put an access key that may write
into FFD_KEY."""
import datetime, json, os, random, sys, urllib.request

BASE = sys.argv[1]
GERMAN = sys.argv[2:] == ["de"]
ENGLISH = {
    "Haferflocken mit Milch": "Porridge with milk", "Milchkaffee": "Latte", "Käsebrot": "Cheese sandwich", "Linsensuppe": "Lentil soup",
    "Kantine: Pasta": "Canteen: pasta", "Apfel": "Apple", "Hähnchen mit Reis": "Chicken with rice", "Quark mit Beeren": "Quark with berries",
    "Oberkörper": "Upper body", "Bankdrücken": "Bench press", "Rudern am Kabel": "Cable row", "Ausdauer": "Cardio", "Crosstrainer": "Cross trainer",
    "Rudergerät": "Rowing machine", "Unterkörper": "Lower body", "Beinpresse": "Leg press", "Kniebeuge": "Squat", "Wanderung": "Hike",
    "Wandern": "Hiking", "Rundweg am See": "Loop around the lake",
}


def say(text):
    """Names are written in German here; the same in English unless German was asked for."""
    return text if GERMAN else ENGLISH.get(text, text)


HEADERS = {"Content-Type": "application/json"}
if os.environ.get("FFD_KEY"):
    HEADERS["Authorization"] = "Bearer " + os.environ["FFD_KEY"]
MEALS = [  # name, amount, unit, kcal, protein, carbs, fat, usual time, likelihood, sugar, caffeine in mg
    ("Haferflocken mit Milch", 300, "g", 385, 16, 57, 9.5, "07:40", .8, 15, 0),
    ("Milchkaffee", 250, "ml", 95, 5, 8, 4.5, "09:30", .9, 8, 80),
    ("Käsebrot", 120, "g", 330, 15, 33, 15, "12:20", .5, 2, 0),
    ("Linsensuppe", 400, "g", 340, 19, 45, 8, "12:45", .4, 6, 0),
    ("Kantine: Pasta", None, "g", 720, None, None, None, "12:30", .3, None, None),
    ("Apfel", 180, "g", 94, .5, 21, .4, "15:30", .6, 19, 0),
    ("Hähnchen mit Reis", 450, "g", 640, 48, 72, 15, "19:10", .5, 3, 0),
    ("Pizza Margherita", 350, "g", 890, 36, 110, 32, "19:30", .3, 9, 0),
    ("Quark mit Beeren", 250, "g", 210, 27, 17, 2, "21:00", .5, 14, None),
]


def send(method, path, body):
    request = urllib.request.Request(BASE + path, json.dumps(body).encode(), HEADERS, method=method)
    urllib.request.urlopen(request).close()


rng, today = random.Random(7), datetime.date.today()
send("PUT", f"/api/goals/{today - datetime.timedelta(120)}", {"kcal": 2400})
send("PUT", f"/api/goals/{today - datetime.timedelta(20)}", {"kcal": 2200, "protein": 130})
for back in range(100, -1, -1):
    if back and rng.random() < .12:
        continue  # forgotten days belong to real life
    for name, amount, unit, kcal, protein, carbs, fat, time, likelihood, sugar, caffeine in MEALS:
        if (time < "16:00" if back == 0 else True) and rng.random() < likelihood:
            f = 1 if amount is None else rng.choice((.8, 1, 1, 1.3))
            part = lambda v: None if v is None else round(v * f, 1)
            send("POST", "/api/entries", dict(day=str(today - datetime.timedelta(back)), time=time, name=say(name), unit=unit,
                 amount=part(amount), kcal=part(kcal), protein=part(protein), carbs=part(carbs), fat=part(fat),
                 sugar=part(sugar), caffeine=part(caffeine)))


def lifts(exercise, kilos, *reps):
    return [dict(exercise=say(exercise), kind="strength", weight=kilos, reps=n) for n in reps]


cross = dict(exercise=say("Crosstrainer"), kind="cardio", duration=1500, distance=4200, level=8, heart_rate=141, kcal=265)
WORKOUTS = {  # weekday: start, end, name, sets, energy of the whole session if a watch measured it
    0: ("07:15", "08:10", "Oberkörper", lifts("Bankdrücken", 60, 10, 10, 8) + lifts("Rudern am Kabel", 45, 12, 12, 10)
        + [dict(exercise="Plank", kind="functional", duration=60)] * 2, None),
    2: ("18:30", "19:10", "Ausdauer", [cross, dict(exercise=say("Rudergerät"), kind="cardio", duration=600, distance=2100, kcal=95)], None),
    4: ("07:15", "08:05", "Unterkörper", lifts("Beinpresse", 120, 12, 12, 10) + lifts("Kniebeuge", 70, 8, 8, 6), 310),
    5: ("20:30", "21:15", "Beat Saber", [dict(exercise="Beat Saber", kind="other", duration=2700, heart_rate=128)], None),
    6: ("10:00", "12:40", "Wanderung", [dict(exercise=say("Wandern"), kind="cardio", duration=9000, distance=11200, ascent=340, note=say("Rundweg am See"))], None),
}
for back in range(100, -1, -1):
    day = today - datetime.timedelta(back)
    if day.weekday() in WORKOUTS and rng.random() < .8:
        time, ended, name, sets, kcal = WORKOUTS[day.weekday()]
        if back or time < "12:00":
            send("POST", "/api/workouts", dict(day=str(day), time=time, ended=ended, name=say(name), sets=sets, kcal=kcal))

kilos = 86.0  # weighed most mornings, slowly going down, with the usual ups and downs
for back in range(100, -1, -1):
    kilos += rng.uniform(-.45, .38)
    if rng.random() < .7:
        send("POST", "/api/measurements", dict(day=str(today - datetime.timedelta(back)), time="07:05", kind="weight", value=round(kilos, 1)))

# Blood pressure and pulse from a cuff every few mornings, the waist every other week, a temperature during one cold.
measure = lambda back, time, kind, value, **more: send("POST", "/api/measurements", dict(day=str(today - datetime.timedelta(back)), time=time, kind=kind, value=value, **more))
for back in range(100, -1, -1):
    if rng.random() < .35:
        upper = round(rng.gauss(126, 6))
        measure(back, "07:10", "blood_pressure", upper, lower=round(upper - rng.gauss(44, 4)))
        measure(back, "07:10", "resting_pulse", round(rng.gauss(59, 3)))
    if back % 14 == 2:
        measure(back, "07:15", "waist", round(96 - (100 - back) * .03, 1))
for back, degrees in ((9, 37.9), (8, 38.4), (7, 37.6), (6, 36.9)):
    measure(back, "19:30", "temperature", degrees)

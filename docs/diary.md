# How the diary works

What can be logged and how the app counts. Part of the documentation of [Fit for Duty](../README.md).

## What can be logged

- Log food and drinks by hand; energy is required; amount, protein, carbohydrates, sugar, fat and caffeine are optional.
- Repeat an earlier meal or workout from a short list with a search. Changing the amount scales the values.
- Log workouts as sets: strength (weight and repetitions, or the help of an assisted machine), functional, endurance
  (time, distance, speed, level, metres climbed, heart rate, energy) and anything else such as a game session. Known
  exercises are suggested as you type, with the sets from last time, and each set shows next to its fields
  what it was in the previous workout.
- Log a visit to the gym exercise by exercise: what is logged within three hours of the start joins the workout that
  is in progress, unless you say otherwise. Workouts that were logged apart can be joined afterwards.
- Log values of the body: weight, waist, blood pressure, resting pulse, temperature and body fat; the height is set
  once in the account. The history shows one of them at a time over the same periods, with how it changed or what it
  was on average, and the BMI and the ratio of waist to height as plain numbers where the height is known.
- Log packaged food by a photo of its barcode, with the values from Open Food Facts.
- Let other programs read the diary or write into it with an access key: Home Assistant, a script, an agent.
- See the day against its goal, and 7, 30 or 90 days in the history: energy, body weight, and the progress of each
  exercise with its best so far.
- See the energy burned that day next to what was eaten, and the deficit or surplus between the two. The energy burned is estimated from
  weight, age and sex plus the workouts. For a workout, the app uses what a watch said for the whole session, otherwise what
  its sets say; what no set says is estimated from the duration of the workout and the body weight. Estimates are shown
  as "about".

**Unknown is not zero.** A missing nutrient stays unknown and the sum is shown as "at least". Days without entries do not
count as zero, and averages leave out the current day because it is still running. A goal applies from its start day, so
earlier days keep the goal they had.

## Repeating

Meals and workouts are repeated in the same way, and from one place only: the button *Repeat an earlier meal* or *Repeat an earlier
workout* in the sheet for a new entry opens a card of its own with a search field and a short list. Choosing one fills
the sheet, to be changed and saved. The list does not grow with the diary:

- It shows a dozen at most (ten workouts), the ones logged last first, up to the day the entry is for.
- A name that was used several times stands for its latest entry, so a workout done every Monday is one line.
- Everything else is found by typing: a part of the name, for workouts also of an exercise, through the whole diary.

## Workouts

A workout is one visit: a title, a time, and sets in the order they were done. The form shows each exercise once with
all its sets, even where they alternate with another exercise in a superset; saving keeps the order.

- **Adding to a workout in progress.** While logging for today, *Belongs to* names the latest workout that began within the
  last three hours. The new sets are appended to it; its title, time and energy stay. Choose *New workout* for a
  second one on the same day.
- **Repeating.** A new workout can start from an earlier one: *Repeat an earlier workout* copies the title, exercises
  and sets as they were, to be changed where today differs. Energy and heart rate are left out, because they were measured on that earlier
  day. There are no separate templates to keep up to date: next week starts from this week.
- **Joining afterwards.** Open a workout, choose another one of the same day under *Belongs to* and save. The sets are
  put in chronological order, and the joined workout begins when the earlier one began. This cannot be undone.
- **Assisted machines.** For assisted pull-ups or dips, *+ Assist* adds the counterweight as a field of its own. It is
  not weight moved: more of it means less work, so it is kept apart from the weight.
- **History.** *History → Workout* first shows the workouts themselves: how many in 7, 30 or 90 days, on how many
  days, how long in all, and the same count for the period before. A bar per day is the time between start and end; a
  workout without an end counts as a workout but has no time, and gets a short mark instead of a bar. The chosen day lists its
  workouts with time, exercises, sets and what they burned.
- **Progress.** Below that, one exercise over time: the best of each day as a curve, the latest day and
  the best so far. What counts is chosen from what was logged for the exercise: the heaviest set, for assisted
  machines the least assist, otherwise the total distance or duration that day, otherwise the most repetitions in one set. With the
  same weight, the day with more repetitions is the better one. No one-rep maximum is calculated: it would be a second estimate.
- **Energy.** If a watch measured the whole workout, that figure is used. Otherwise each set counts with its own value,
  which usually only cardio machines give, and the rest is estimated by the app, not by a model, as
  MET × body weight × hours:
  - a set with a duration from that duration;
  - sets without one, as in strength training, from the time between *Start* and *End* that no set accounts for;
  - with 3.5 MET for strength, 3.8 for functional, 5.0 for cardio and 4.0 for anything else, taken from the
    [2024 Adult Compendium of Physical Activities](https://pacompendium.com/conditioning-exercise/) for moderate effort;
  - with the last body weight up to that day, or, for workouts before any weight was logged, the first weight ever logged.

  The result includes what the body burns at rest in that time, as the displays of machines do, and it is rough: the
  app knows the kind of a set, not how hard it was. It is shown as "about". Without a body weight, or without an end
  for the sets that have no duration, that part is left out, and the day shows "at least" and says which of the two is
  missing. The end is set while logging: adding an exercise to a workout of today moves it to now, and *End: Now* does
  the same for a workout that was entered as a whole.
- **Notes.** A model is asked to put a remark that holds for every set of an exercise on the first set only.

## Body

*Log → Body* first asks which value, then for the value, with day and time. The form remembers the kind that was
logged last.

| Kind | In requests | Unit | Accepted | Kept to |
|---|---|---|---|---|
| Weight | `weight` | kg | 20 to 500 | 0.01 |
| Waist | `waist` | cm | 30 to 300 | 0.1 |
| Blood pressure | `blood_pressure` | mmHg | upper 50 to 300, lower 20 to 200 and below the upper one | 1 |
| Resting pulse | `resting_pulse` | beats per minute | 20 to 250 | 1 |
| Temperature | `temperature` | °C | 30 to 45 | 0.01 |
| Body fat | `body_fat` | % | 1 to 75 | 0.1 |

A blood pressure is one measurement of two values: `value` is the upper one, `lower` the lower one, and neither is
saved without the other. Several measurements on one day are fine, and the history counts the last one of each day.
Days without a measurement stay empty; nothing is filled in between. For weight, waist, temperature and body fat the
history says how the value changed, the last measured day minus the first one of the period; for blood pressure and
resting pulse it says the mean of the measured days. Each chart shows at least a span that fits its kind (2 kg, 20
mmHg), so that the usual ups and downs of a week do not look like a fall. The day view shows the weight in large type
and lists everything else that was measured below it.

The height is set once under *My account*, in centimetres. With it, the BMI stands next to each weight and the ratio
of waist to height next to each waist, as numbers without any judgement of them. None of this is ever sent to a
model, and the app reads no meaning into a value: it is a diary, not a medical device.

### Energy burned in a day

With a weight, the year of birth and the sex, the app estimates the energy burned that day and shows the deficit or surplus
against what was eaten:

- **At rest:** the formula the German Nutrition Society (DGE) gives in its
  [questions and answers on energy intake](https://www.dge.de/gesunde-ernaehrung/faq/energiezufuhr/) (question 6):
  (0.047 × kg − 0.01452 × age + 3.21) × 239 kcal a day, with 1.009 added inside the brackets for men. The weight is
  the one of that time, as for workouts. It is a formula for adults.
- **Everyday life:** times the level of activity from the same source (question 9): 1.4 mostly sitting, 1.6 sitting with
  some standing or walking, 1.8 mostly standing or walking, 2.0 physically hard work. These are the lower ends of the
  ranges, because sport is not part of them here. If no level has been chosen, 1.4 is used.
- **Workouts:** added with what they burned. That figure includes what the body burns anyway during the workout, so the
  time between its start and end is taken out of everyday life instead of being counted twice.

A day without logged food has no balance, and a day with a workout that could not be estimated in full shows "at
least". Without one of the three values there is no estimate; the day then says what is missing.

## Install as an app

The page is a web app that can be installed: in Chrome or Edge with *Install app* / *Add to Home screen*, in
Safari with *Share → Add to Home Screen*. It then opens without the browser's bars, has its own icon, and a long press
on the icon offers *Log food*, *Log workout* and *Log weight*. Browsers only offer this over HTTPS (or on localhost). These three names
and the description come from a file the browser reads before anybody is signed in, so they are English for everybody.

It stays an online app: there is no offline mode, because a diary that silently keeps entries on one phone would not be
a diary one can trust. The icon is drawn by `dev/icons.py`.

## Open pages keep up

A page that is open follows its diary. What you log on the phone appears on the tablet at once, and so does what a
script or Home Assistant sends with an access key. Nothing you are typing is touched: the view behind an open sheet
loads again, the sheet stays as it is.

The same connection tells an open page when the server has been updated. The page then loads itself again, so nobody
goes on working with the interface of the version before. It does that in place and only when nobody is in the
middle of something: no sheet or menu is open, nothing is being typed, no notice is showing and the page has not
been touched for five seconds. The new page opens at the same day, the same range of the history and the same place
on the page. The app never goes anywhere by itself.

Each open page keeps one request open for this (`GET /api/events`, server-sent events), and all the server says on it
is that something changed; the page then asks for what it shows the usual way. A page in the background closes the
request and catches up when it is back. An open page costs the server about a quarter of a megabyte of memory and,
every 25 seconds, one line and one look whether its sign-in still holds.

- **Behind a reverse proxy** the answer has to be passed on as it comes instead of being collected. Caddy and Traefik
  do that by themselves. For nginx the app sends `X-Accel-Buffering: no`; its `proxy_read_timeout` must stay above 25
  seconds, which the default does.
- **Without a reverse proxy**, over plain HTTP/1.1, a browser opens at most six connections to one host, and every
  visible tab of the diary holds one of them.
- **If the request cannot stay open**, the app works as it did without: a page loads again when it comes back to the
  front, and learns of an update with its next request.
- Only the pages of the same person are told, an access key cannot listen, and one person can have twelve pages open.
- Only what goes through the app is noticed. Several containers on one database would each tell only their own pages.

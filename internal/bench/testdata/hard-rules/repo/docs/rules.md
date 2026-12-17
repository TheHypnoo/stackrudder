# Free time

`Free` returns when a venue can still be booked between `from` and `to`.

1. An opening repeats every week on its weekday. `Start` and `End` are local wall
   clock times (`HH:MM`) in the venue's location. `24:00` is valid as an end only.
2. When `End` is not later than `Start`, the opening ends on the next day.
3. A closed date cancels the openings that start on that local date. An opening that
   started the evening before still runs to its end.
4. Openings that overlap or touch become one before anything is subtracted.
5. A booking takes its own time plus `Cleaning` after it. Nothing is taken before it.
   Bookings may overlap and come in any order.
6. Only time from `from` up to `to` counts, including the rest of an opening that
   started before `from`.
7. After all of the above, slots shorter than `Shortest` are dropped.
8. Slots are sorted, expressed in the venue's location, and never nil.
9. A malformed opening time, or a booking that does not end after it starts, is an
   error that contains the index of the offending element.
10. The venue passed by the caller is never modified.

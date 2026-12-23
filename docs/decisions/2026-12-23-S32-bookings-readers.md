# Bookings have their own readers, chosen by the trip's maker

Status: Proposed (the profiles thread, 23 December 2026; not yet seen by Taylor)

Spec 06S and QA-TRAVEL say a traveler can see the shared itinerary without the organizer's receipt, route or private document, and the coordinator asked that confirmation numbers stay private to the people the trip's owner picks. So a booking never follows the trip's audience. It is sealed and readable by the trip's maker, whoever added it, and the readers the trip's maker picks from the people on the trip (empty at first). Removing someone from the trip removes them as a reader. Sharing the trip with the whole group changes nothing about bookings.

Easy to change: the rule is one function, `bookingAudience` in `server/internal/trips/bookings.go`.

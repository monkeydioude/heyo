// Package loadtest hammers a running heyo with the four actions the services
// do all day: subscribe, unsubscribe, publish to a topic with subscribers and
// publish to a topic without any. It keeps a set rate for a set time, prints
// what happened every second, and stops at the first sign that heyo breaks:
//
//   - heyo is down: it stops answering its healthcheck;
//   - delivery: a witness (a subscriber that stays for the whole run) misses
//     a message heyo acked, or gets one twice;
//   - rate not held: the set rate cannot be kept for a few seconds in a row;
//   - growth: heyo's goroutines or memory pass a ceiling, or goroutines stay
//     above their level from before the run once every client has left.
package loadtest

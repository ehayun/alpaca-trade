package consts

import "github.com/gogf/gf/v2/errors/gcode"

// CodeUser marks an error whose message is Hebrew text that is safe to show the user.
// Business codes must be > 1000 (GoFrame convention).
var CodeUser = gcode.New(1001, "user error", nil)

// CodeOrderUnknown means the broker may already have the order.
var CodeOrderUnknown = gcode.New(1002, "order status unknown", nil)

const MsgOrderUnknown = "לא ידוע אם הפקודה התקבלה. יש לבדוק מול Alpaca לפני שליחה נוספת."

// MsgInternal is shown for any error that is not safe to expose.
const MsgInternal = "אירעה שגיאה, נסו שוב מאוחר יותר"

// Checks the guidance for TabularData.
// Run: swift builtin/checks/csv/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import Foundation
import TabularData

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

let csv = "zip,phone,order,code\n01234,+15551234567,9007199254740993,NA\n02139,5551234,12345678901234567890,US\n"
let data = Data(csv.utf8)
let guessed = try DataFrame(csvData: data)
check("a column of zip codes becomes Int and loses its zeros", guessed["zip"][0] as? Int == 1234, guessed["zip"][0] as Any)
check("a phone number loses its +", guessed["phone"][0] as? Int == 15551234567, guessed["phone"][0] as Any)
check("one long number makes the column Double and changes the others", guessed["order"][0] as? Double == 9007199254740992, guessed["order"][0] as Any)
check("the text NA (Namibia) becomes nil", guessed["code"][0] == nil, guessed["code"][0] as Any)

var options = CSVReadingOptions()
options.nilEncodings = [""]
let types: [String: CSVType] = ["zip": .string, "phone": .string, "order": .string, "code": .string]
let typed = try DataFrame(csvData: data, types: types, options: options)
let row = ["zip", "phone", "order", "code"].map { typed[$0][0] as? String ?? "nil" }
check("with types: and nilEncodings the text is unchanged", row == ["01234", "+15551234567", "9007199254740993", "NA"], row)

var message = ""
do { _ = try DataFrame(csvData: Data("a,b\n1,2\n3\n".utf8)) } catch { message = "\(error)" }
check("one row with a missing column fails the whole file", !message.isEmpty, message)
message = ""
do { _ = try DataFrame(csvData: Data("a,b\n1,2,3\n".utf8)) } catch { message = "\(error)" }
check("so does one with an extra column", !message.isEmpty, message)

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)

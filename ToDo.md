# ToDo


Provide a way for users to edit their profile - Done

For users that connect for the first time via google (oAuth) they need to be asked to complete their profile. - Done

Prevent del user if there are any associated records - Done

Add functionality to record. This will involve adding some DB tables, code to add the records, code to view/edit the records. - Done
Payments - Should be related to bookings - Done
Refunds - should be related to payments. - Done
Add the views to the UI menu

What can be doen to fix the following
GitHub found 2 vulnerabilities on VinceJnz/TM's default branch (1 critical, 1 low). To find out more, visit:
remote:      https://github.com/VinceJnz/TM/security/dependabot


Ensure all styles are stored in a css file

Ensure all the SysAdmin and Admin menu items are under the correct sub-menu. - Done


Fix the error in oAuthRegistrationView.go



# Trips, Bookings and questionnaires
Trips page - Booking questions button: the way this works makes no sense. The trip questionnaires should not be edited here. At the very most there should only be a link (via a dropdown selector) to the chosen questionnaire.

There should be separate UI page for edititng trip_questionnaires. This should be renamed from at_trip_questionnaires to at_questionnaires.

The questionnaires should be associated with trips so that when someone makes a booking they are presented with the questionnaire and the data entered from the questionnaire should be stored against each person in the booking in trip_answers.

Somehow a questionnaire that has answers associated with it needs to be preserved so that the answers are not invalidated when a questionnaire is changed.
Need to research this and provide a good way to handle this.

Group bookings can be removed from the UI and DB. This was an idea that is not needed.

# DB History
The DB has fields called created and modified.
These are intended to be used in association with history tables.

I think history needs to be kept for the following tables:
* Users
* Trips
* Payments
* Refunds
* Booking vouchers
* Trip cost groups
* Trip difficulty
* Trip type
* User age group
* Booking status
* Season

It may be worth using history for all tables, for audit purposes.



# Payment system

The payment system needs a rethink.
At the moment the booking is matched automatically based on the various attributes of the user. However this could be disconnected so that the person placing the booking would need to choose what product/varient to book.

So could be products/services with variants.
For example:
* Booking a night at the Lodge is a product, and variants might include summer/winter, member/non-member, age group.
* Hiring a tent is a product, and varients could be day rate, weekly rate, or tent size, member only.
* Membership is a product with an ananual chage, and varients such as individual, couple, family, youth, life (For a life member there is no ongoing charge).

Vouchers would be used for special cases.



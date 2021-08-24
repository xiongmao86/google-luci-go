luci.notifier_template(
    name = "template",
    body = "\nfoo",
)

# Expect errors:
#
# Traceback (most recent call last):
#   //testdata/notifiable/notifier_template_bad_contents.star: in <toplevel>
#   <builtin>: in _notifier_template
#   <builtin>: in fail
# Error: bad "body": second line must be blank in body of email template "template"

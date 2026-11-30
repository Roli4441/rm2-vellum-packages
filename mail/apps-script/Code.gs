// rm-mail push: sends the latest inbox messages of this account to the VM.
// Run setup() once; it installs a 5-minute trigger. Reading via GmailApp
// does not mark anything as read.

const PUSH_URL = '@PUSH_URL@';  // https://<host>/mail/push/<token>/<name>
const LIMIT = 30;
const MAX_BODY = 30000;

function push() {
  const threads = GmailApp.search('in:inbox', 0, LIMIT);
  const messages = threads.map(function (thread) {
    const m = thread.getMessages().pop();
    return {
      uid: m.getId(),
      from: m.getFrom(),
      to: m.getTo(),
      subject: m.getSubject(),
      date: Math.floor(m.getDate().getTime() / 1000),
      unread: m.isUnread(),
      body: m.getPlainBody().slice(0, MAX_BODY),
      attachments: m.getAttachments({includeInlineImages: false}).map(function (a) { return a.getName(); }),
    };
  });
  const res = UrlFetchApp.fetch(PUSH_URL, {
    method: 'post',
    contentType: 'application/json',
    payload: JSON.stringify({accountName: Session.getActiveUser().getEmail(), messages: messages}),
    muteHttpExceptions: true,
  });
  if (res.getResponseCode() !== 200) {
    throw new Error('push failed: HTTP ' + res.getResponseCode() + ' ' + res.getContentText());
  }
  console.log(res.getContentText());
}

function setup() {
  ScriptApp.getProjectTriggers().forEach(function (t) { ScriptApp.deleteTrigger(t); });
  ScriptApp.newTrigger('push').timeBased().everyMinutes(5).create();
  push();
}

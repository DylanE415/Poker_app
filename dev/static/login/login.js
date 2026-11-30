const form = document.getElementById('f');
const msg = document.getElementById('msg');
const submitBtn = document.getElementById('submit');

const signupBox = document.getElementById('signupBox');
const signupText = document.getElementById('signupText');
const signupLink = document.getElementById('signupLink');

// filled in after signing up
form.username.value = new URLSearchParams(location.search).get('username') || '';

function show(type, text){
  msg.className = 'msg ' + (type||'');
  msg.textContent = text || '';
}

// pass a username to point the user to sign up, or nothing to reset
function highlightSignup(missingName){
  signupBox.classList.toggle('highlight', !!missingName);
  signupText.textContent = missingName
    ? `No account named "${missingName}". Create one:`
    : "Don't have an account?";
  signupLink.href = missingName ? '/signup?username=' + encodeURIComponent(missingName) : '/signup';
}

form.username.addEventListener('input', () => highlightSignup(''));

form.addEventListener('submit', async (e) => {
  e.preventDefault();
  show('', '');
  highlightSignup('');
  if (!form.password.value.trim()) {
    show('error', 'Password is required');
    form.password.focus();
    return;
  }
  submitBtn.disabled = true;

  const payload = {
    username: form.username.value.trim(),
    password: form.password.value
  };

  try {
    const res = await fetch('/login', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(payload),
      credentials: 'include'
    });

    if (res.ok) {
      show('ok', 'Logged in! Redirecting…');
      window.location.href = '/play';
    } else if (res.status === 404) {
      show('error', 'That account does not exist.');
      highlightSignup(payload.username);
    } else {
      const text = await res.text();
      show('error', text || 'Invalid credentials');
    }
  } catch {
    show('error', 'Network error');
  } finally {
    submitBtn.disabled = false;
  }
});

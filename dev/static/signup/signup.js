const form = document.getElementById('f');
const msg = document.getElementById('msg');
const submitBtn = document.getElementById('submit');

// the login page passes along the username that wasn't found
form.username.value = new URLSearchParams(location.search).get('username') || '';

function show(type, text){
  msg.className = 'msg ' + (type||'');
  msg.textContent = text || '';
}

// the server checks these again; this just gives a faster message
function problemWith(username, password, confirm){
  if (!/^[A-Za-z0-9_-]{3,16}$/.test(username)) return 'Username must be 3-16 letters, numbers, _ or -';
  if (!password.trim()) return 'Password is required';
  if (password !== confirm) return 'Passwords do not match';
  return '';
}

form.addEventListener('submit', async (e) => {
  e.preventDefault();
  const username = form.username.value.trim();
  const password = form.password.value;

  const problem = problemWith(username, password, form.confirm.value);
  if (problem) { show('error', problem); return; }

  show('', '');
  submitBtn.disabled = true;
  try {
    const res = await fetch('/signup', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({ username, password }),
      credentials: 'include'
    });

    if (res.ok) {
      show('ok', 'Account created! Taking you to sign in…');
      setTimeout(() => { location.href = '/login?username=' + encodeURIComponent(username); }, 1200);
      return; // keep the button disabled while redirecting
    }
    show('error', (await res.text()) || 'Sign up failed');
  } catch {
    show('error', 'Network error');
  }
  submitBtn.disabled = false;
});

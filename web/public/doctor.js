// Taifa Care — Doctor / Receptionist Counter JavaScript Logic

let currentDoctorId = 'doc-1';
let currentQueue = 0;
let avgConsult = 15;

document.addEventListener('DOMContentLoaded', () => {
  setupDoctorDashboard();
});

function showToast(message, type = 'info') {
  const container = document.getElementById('toastContainer');
  const toast = document.createElement('div');
  toast.className = 'toast';
  toast.innerHTML = `<span>${type === 'success' ? '✅' : '🔔'}</span> <span>${message}</span>`;
  container.appendChild(toast);
  setTimeout(() => {
    toast.style.opacity = '0';
    setTimeout(() => toast.remove(), 300);
  }, 3500);
}

function setupDoctorDashboard() {
  const select = document.getElementById('doctorSelect');
  if (select) {
    select.addEventListener('change', (e) => {
      currentDoctorId = e.target.value;
      loadDoctorQueue();
    });
  }

  const btnDec = document.getElementById('btnDecrement');
  if (btnDec) {
    btnDec.addEventListener('click', () => adjustQueue(-1));
  }

  const btnInc = document.getElementById('btnIncrement');
  if (btnInc) {
    btnInc.addEventListener('click', () => adjustQueue(1));
  }

  const walkInForm = document.getElementById('walkInForm');
  if (walkInForm) {
    walkInForm.addEventListener('submit', handleWalkInSubmit);
  }

  loadDoctorQueue();
}

async function loadDoctorQueue() {
  try {
    const res = await fetch(`/doctors/congestion?doctor_id=${currentDoctorId}`);
    if (!res.ok) throw new Error('Failed to fetch doctor congestion');
    const data = await res.json();

    currentQueue = data.current_queue;
    avgConsult = data.avg_consult_time;

    updateUI(data.congestion_level, data.estimated_wait_mins);
  } catch (err) {
    console.error(err);
    showToast('Failed to load queue: ' + err.message, 'error');
  }
}

async function adjustQueue(delta) {
  try {
    // Get token if available (e.g. from localStorage) or fallback to internal adjust
    const token = localStorage.getItem('taifacare_token');
    const headers = { 'Content-Type': 'application/json' };
    if (token) {
      headers['Authorization'] = 'Bearer ' + token;
    }

    const res = await fetch('/doctors/queue', {
      method: 'PATCH',
      headers: headers,
      body: JSON.stringify({
        doctor_id: currentDoctorId,
        delta: delta,
      }),
    });

    if (!res.ok) {
      const errData = await res.json();
      throw new Error(errData.error || 'Failed to update queue');
    }

    const data = await res.json();
    currentQueue = data.current_queue;
    const estWait = data.est_wait_time_mins;

    let level = 'Low';
    if (estWait > 60) level = 'High';
    else if (estWait >= 30) level = 'Moderate';

    updateUI(level, estWait);
    showToast(delta > 0 ? '➕ Patient added to waiting room' : '➖ Patient entered consult room', 'success');
  } catch (err) {
    showToast(err.message, 'error');
  }
}

async function handleWalkInSubmit(e) {
  e.preventDefault();

  const name = document.getElementById('walkInName').value.trim();
  const notes = document.getElementById('walkInNotes').value.trim();

  try {
    const res = await fetch('/doctors/walk-in', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        doctor_id: currentDoctorId,
        patient_name: name,
        notes: notes,
      }),
    });

    if (!res.ok) throw new Error('Failed to register walk-in patient');
    const data = await res.json();

    document.getElementById('walkInForm').reset();
    showToast(`✅ ${name} registered! Assigned Queue Position #${data.walk_in.queue_position}`, 'success');
    loadDoctorQueue();
  } catch (err) {
    showToast(err.message, 'error');
  }
}

function updateUI(level, estWait) {
  document.getElementById('queueDisplay').innerText = currentQueue;
  document.getElementById('counterEstWait').innerText = `${estWait} mins`;
  document.getElementById('counterAvgConsult').innerText = `${avgConsult} mins`;

  const badge = document.getElementById('counterCongestionBadge');
  badge.className = 'congestion-badge';

  if (level === 'High') {
    badge.classList.add('congestion-high');
    badge.innerText = 'HIGH CONGESTION (>60M)';
  } else if (level === 'Moderate') {
    badge.classList.add('congestion-moderate');
    badge.innerText = 'MODERATE WAIT (30-60M)';
  } else {
    badge.classList.add('congestion-low');
    badge.innerText = 'LOW CONGESTION (<30M)';
  }
}

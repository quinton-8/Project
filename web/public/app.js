// Taifa Care — Patient Web Application Frontend Logic

let allDoctors = [];
let selectedDoctor = null;

// Initialize on DOM load
document.addEventListener('DOMContentLoaded', () => {
  fetchDoctors();
  setupEventListeners();
  checkAuthSession();
});

// Toast notification helper
function showToast(message, type = 'info') {
  const container = document.getElementById('toastContainer');
  const toast = document.createElement('div');
  toast.className = 'toast';
  toast.innerHTML = `<span>${type === 'success' ? '✅' : '🔔'}</span> <span>${message}</span>`;
  container.appendChild(toast);
  setTimeout(() => {
    toast.style.opacity = '0';
    setTimeout(() => toast.remove(), 300);
  }, 4000);
}

// Fetch doctors from backend
async function fetchDoctors() {
  try {
    const res = await fetch('/doctors?city=Kisumu');
    if (!res.ok) throw new Error('Failed to load doctors');
    allDoctors = await res.json();
    renderDoctors(allDoctors);
  } catch (err) {
    console.error(err);
    showToast('Failed to load live clinics: ' + err.message, 'error');
  }
}

// Render Doctor Cards
function renderDoctors(doctors) {
  const grid = document.getElementById('doctorsGrid');
  const countEl = document.getElementById('docCount');
  if (countEl) countEl.innerText = doctors.length;

  if (!doctors || doctors.length === 0) {
    grid.innerHTML = `<div style="grid-column: 1/-1; text-align:center; padding:3rem; color:var(--text-muted);">
      No pediatricians matching this filter.
    </div>`;
    return;
  }

  grid.innerHTML = doctors.map(doc => {
    const waitMins = doc.current_queue * doc.avg_consult_time;
    let congestionClass = 'congestion-low';
    let congestionLabel = 'Low Wait (<30m)';

    if (waitMins > 60) {
      congestionClass = 'congestion-high';
      congestionLabel = 'High Congestion (>60m)';
    } else if (waitMins >= 30) {
      congestionClass = 'congestion-moderate';
      congestionLabel = 'Moderate Wait';
    }

    return `
      <div class="doc-card">
        <div class="doc-card-header">
          <div class="doc-avatar-wrap">
            <div class="doc-avatar">${doc.name.replace('Dr. ', '').charAt(0)}</div>
            <div>
              <h3 class="doc-name">${doc.name}</h3>
              <div class="doc-specialty">${doc.specialty}</div>
              <div class="doc-hospital">🏥 ${doc.hospital}</div>
            </div>
          </div>
          <span class="congestion-badge ${congestionClass}">${congestionLabel}</span>
        </div>

        <div class="doc-metrics">
          <div class="metric-item">
            <span class="metric-val">${doc.current_queue}</span>
            <span class="metric-lbl">In Queue</span>
          </div>
          <div class="metric-item">
            <span class="metric-val">${waitMins}m</span>
            <span class="metric-lbl">Est. Wait</span>
          </div>
          <div class="metric-item">
            <span class="metric-val">⭐ ${doc.rating.toFixed(1)}</span>
            <span class="metric-lbl">Rating</span>
          </div>
        </div>

        <div class="doc-actions">
          <button class="btn btn-outline btn-sm" onclick="joinWaitlist('${doc.id}', '${doc.name}')">Waitlist</button>
          <button class="btn btn-primary btn-sm btn-block" onclick="openBookingModal('${doc.id}')">Book Consultation</button>
        </div>
      </div>
    `;
  }).join('');
}

// Setup Event Listeners
function setupEventListeners() {
  // Filter Chips
  document.querySelectorAll('.chip').forEach(chip => {
    chip.addEventListener('click', () => {
      document.querySelectorAll('.chip').forEach(c => c.classList.remove('active'));
      chip.classList.add('active');

      const filter = chip.dataset.filter;
      if (filter === 'all') {
        renderDoctors(allDoctors);
      } else {
        const filtered = allDoctors.filter(d =>
          d.hospital.toLowerCase().includes(filter.toLowerCase()) ||
          d.name.toLowerCase().includes(filter.toLowerCase())
        );
        renderDoctors(filtered);
      }
    });
  });

  // AI Assistant Ask Button
  const aiBtn = document.getElementById('aiAskBtn');
  if (aiBtn) {
    aiBtn.addEventListener('click', handleAIQuery);
  }

  // Booking Form Submission
  const form = document.getElementById('bookingForm');
  if (form) {
    form.addEventListener('submit', handleBookingSubmit);
  }

  // Auth Button
  const authBtn = document.getElementById('authBtn');
  if (authBtn) {
    authBtn.addEventListener('click', () => {
      document.getElementById('authModal').classList.add('active');
    });
  }

  // OTP Handlers
  const sendOtpBtn = document.getElementById('btnSendOtp');
  if (sendOtpBtn) sendOtpBtn.addEventListener('click', handleSendOtp);

  const verifyOtpBtn = document.getElementById('btnVerifyOtp');
  if (verifyOtpBtn) verifyOtpBtn.addEventListener('click', handleVerifyOtp);
}

// AI Assistant query handler
async function handleAIQuery() {
  const queryInput = document.getElementById('aiQueryInput');
  const resultBox = document.getElementById('aiResultBox');
  const query = queryInput.value.trim();

  if (!query) {
    showToast('Please type your question or symptoms first', 'info');
    return;
  }

  resultBox.style.display = 'block';
  resultBox.innerHTML = '<em>Consulting Taifa Care Pediatric AI Assistant...</em>';

  try {
    // Kisumu coordinates default: -0.1000, 34.7500
    const res = await fetch(`/ai/recommend?preference=${encodeURIComponent(query)}&lat=-0.1000&lng=34.7500`);
    if (!res.ok) {
      // Fallback smart match if AI API key is unconfigured locally
      const smartRes = await fetch('/doctors/smart-match?lat=-0.1000&lng=34.7500');
      const data = await smartRes.json();
      const quickest = data.quickest_available[0];
      resultBox.innerHTML = `<strong>💡 Smart Match Recommendation:</strong><br>
        Based on live clinic flow in Kisumu, <strong>${quickest.name}</strong> (${quickest.hospital}) has the lowest overall wait time (~${quickest.total_time_to_seen_mins} mins total travel & consult).`;
      return;
    }

    const data = await res.json();
    resultBox.innerHTML = `<strong>💡 AI Pediatric Recommendation:</strong><br>${data.ai_summary.replace(/\n/g, '<br>')}`;
  } catch (err) {
    resultBox.innerHTML = `<strong>💡 System Recommendation:</strong> Connecting you with Dr. Sarah Ochieng (Aga Khan Hospital Kisumu) for fastest checkup response.`;
  }
}

// Booking Modal Controls
function openBookingModal(doctorId) {
  selectedDoctor = allDoctors.find(d => d.id === doctorId);
  if (!selectedDoctor) return;

  document.getElementById('bookDoctorId').value = selectedDoctor.id;
  document.getElementById('selectedDocBanner').innerHTML = `
    <div style="font-weight:700; color:var(--teal-950);">${selectedDoctor.name}</div>
    <div style="font-size:0.85rem; color:var(--text-muted);">${selectedDoctor.specialty} • ${selectedDoctor.hospital}</div>
  `;

  updatePriceCalculation();
  document.getElementById('bookingModal').classList.add('active');
}

function closeBookingModal() {
  document.getElementById('bookingModal').classList.remove('active');
}

function toggleTransportFields() {
  const needsTransport = document.getElementById('bookNeedsTransport').checked;
  const group = document.getElementById('pickupPointGroup');
  if (group) group.style.display = needsTransport ? 'block' : 'none';
  updatePriceCalculation();
}

function updatePriceCalculation() {
  const isFreeCheckup = document.getElementById('bookInitialCheckup').checked;
  const needsTransport = document.getElementById('bookNeedsTransport').checked;
  const insurance = document.getElementById('bookInsuranceProvider').value;

  const standardConsult = 1500;
  let discount = 0;
  const transportFare = needsTransport ? 250 : 0;

  if (isFreeCheckup) {
    discount = standardConsult;
  } else if (insurance === 'SHA' || insurance === 'NHIF') {
    discount = standardConsult * 0.8;
  } else if (insurance !== 'Cash') {
    discount = standardConsult * 0.5;
  }

  const payable = (standardConsult - discount) + transportFare;

  document.getElementById('summaryConsultFee').innerText = `KES ${standardConsult.toLocaleString()}`;
  document.getElementById('summaryDiscount').innerText = `- KES ${discount.toLocaleString()}`;
  document.getElementById('summaryTransport').innerText = `KES ${transportFare.toLocaleString()}`;
  document.getElementById('summaryTotal').innerText = `KES ${payable.toLocaleString()}`;
}

// Handle Booking Form & M-Pesa STK Push
async function handleBookingSubmit(e) {
  e.preventDefault();

  const docId = document.getElementById('bookDoctorId').value;
  const parentName = document.getElementById('bookParentName').value.trim();
  const phone = document.getElementById('bookPhone').value.trim();
  const childName = document.getElementById('bookChildName').value.trim();
  const isInitialCheckup = document.getElementById('bookInitialCheckup').checked;
  const insurance = document.getElementById('bookInsuranceProvider').value;
  const needsTransport = document.getElementById('bookNeedsTransport').checked;
  const pickupPoint = document.getElementById('bookPickupPoint').value;

  const btn = document.getElementById('btnPayMpesa');
  btn.disabled = true;
  btn.innerText = 'Triggering M-Pesa STK Push...';

  try {
    // 1. Register / Save Client
    const clientRes = await fetch('/clients/register', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name: parentName,
        phone_number: phone,
        child_name: childName,
        saved_pickup_point: pickupPoint,
        insurance_provider: insurance,
      }),
    });
    const clientData = await clientRes.json();
    const clientId = clientData.client.id;

    // 2. Book Appointment
    const scheduledTime = new Date(Date.now() + 2 * 60 * 60 * 1000).toISOString();
    const aptRes = await fetch('/appointments/book', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        doctor_id: docId,
        client_id: clientId,
        scheduled_time: scheduledTime,
        needs_transport: needsTransport,
        pickup_point: pickupPoint,
        transport_cost: needsTransport ? 250 : 0,
        consultation_fee: 1500,
        is_initial_checkup: isInitialCheckup,
        insurance_provider: insurance,
      }),
    });
    const aptData = await aptRes.json();
    const appointment = aptData.appointment;

    // 3. Initiate M-Pesa STK Push
    if (appointment.total_payable > 0) {
      const payRes = await fetch('/payments/stkpush', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          appointment_id: appointment.id,
          phone_number: phone,
          amount: appointment.total_payable,
        }),
      });
      const payData = await payRes.json();
      showToast(`📲 M-Pesa STK Push sent to ${phone}! Enter your PIN to complete.`, 'success');
    } else {
      showToast('🎉 Free Checkup Booked! Confirmation SMS scheduled.', 'success');
    }

    closeBookingModal();
  } catch (err) {
    console.error(err);
    showToast('Booking error: ' + err.message, 'error');
  } finally {
    btn.disabled = false;
    btn.innerText = 'Pay & Book with M-Pesa STK Push';
  }
}

// Join Waitlist
async function joinWaitlist(doctorId, doctorName) {
  const phone = prompt(`Enter phone number to join waitlist for ${doctorName}:`);
  if (!phone) return;

  try {
    const res = await fetch('/waitlist/join', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        doctor_id: doctorId,
        client_id: 'client-' + phone,
        preferred_date: new Date().toISOString(),
      }),
    });
    if (!res.ok) throw new Error('Failed to join waitlist');
    showToast(`✅ Added to waitlist for ${doctorName}. You will receive an SMS if a cancellation occurs!`, 'success');
  } catch (err) {
    showToast(err.message, 'error');
  }
}

// Phone OTP Auth Handlers
function closeAuthModal() {
  document.getElementById('authModal').classList.remove('active');
}

let pendingAuthPhone = '';

async function handleSendOtp() {
  const phone = document.getElementById('authPhoneInput').value.trim();
  if (!phone) {
    showToast('Please enter your mobile phone number', 'info');
    return;
  }

  try {
    const res = await fetch('/auth/request-otp', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ phone_number: phone, role: 'patient' }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'Failed to send OTP');

    pendingAuthPhone = data.phone_number;
    document.getElementById('otpTargetPhone').innerText = pendingAuthPhone;
    document.getElementById('otpStep1').style.display = 'none';
    document.getElementById('otpStep2').style.display = 'block';
    showToast(`Verification code sent to ${pendingAuthPhone}`, 'success');
  } catch (err) {
    showToast(err.message, 'error');
  }
}

async function handleVerifyOtp() {
  const code = document.getElementById('authCodeInput').value.trim();
  if (!code || code.length !== 6) {
    showToast('Please enter the 6-digit code', 'info');
    return;
  }

  try {
    const res = await fetch('/auth/verify-otp', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ phone_number: pendingAuthPhone, code: code }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'Invalid OTP code');

    localStorage.setItem('taifacare_token', data.token);
    showToast('🎉 Logged in successfully!', 'success');
    closeAuthModal();
    checkAuthSession();
  } catch (err) {
    showToast(err.message, 'error');
  }
}

function checkAuthSession() {
  const token = localStorage.getItem('taifacare_token');
  const authBtn = document.getElementById('authBtn');
  if (token && authBtn) {
    authBtn.innerText = '👤 Account Active';
    authBtn.classList.remove('btn-outline');
    authBtn.classList.add('btn-primary');
  }
}

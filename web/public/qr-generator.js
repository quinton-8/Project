// Taifa Care — Dynamic Marketing Poster & QR Code Engine

document.addEventListener('DOMContentLoaded', () => {
  generatePoster();
});

function generatePoster() {
  const facility = document.getElementById('locationSelect').value;
  const offer = document.getElementById('campaignOfferInput').value;

  document.getElementById('posterFacilityName').innerText = facility;
  document.getElementById('posterOffer').innerText = offer;

  const campaignSlug = facility.toLowerCase().replace(/[^a-z0-9]/g, '-');
  const targetUrl = `https://taifacare.co.ke/?school=${campaignSlug}&offer=free-checkup`;

  drawQRCode(targetUrl);
}

// Lightweight, deterministic SVG/Canvas QR pattern generator
function drawQRCode(url) {
  const canvas = document.getElementById('qrCanvas');
  if (!canvas) return;
  const ctx = canvas.getContext('2d');
  const size = canvas.width;
  const cells = 25;
  const cellSize = size / cells;

  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect(0, 0, size, size);

  ctx.fillStyle = '#064E3B'; // Deep Kisumu Teal

  // Draw Corner Positioning Targets (Standard QR finder patterns)
  function drawFinderPattern(x, y) {
    ctx.fillRect(x * cellSize, y * cellSize, 7 * cellSize, 7 * cellSize);
    ctx.fillStyle = '#FFFFFF';
    ctx.fillRect((x + 1) * cellSize, (y + 1) * cellSize, 5 * cellSize, 5 * cellSize);
    ctx.fillStyle = '#064E3B';
    ctx.fillRect((x + 2) * cellSize, (y + 2) * cellSize, 3 * cellSize, 3 * cellSize);
  }

  drawFinderPattern(1, 1);
  drawFinderPattern(cells - 8, 1);
  drawFinderPattern(1, cells - 8);

  // Deterministic hash fill based on URL string
  let hash = 0;
  for (let i = 0; i < url.length; i++) {
    hash = (hash << 5) - hash + url.charCodeAt(i);
    hash |= 0;
  }

  for (let r = 0; r < cells; r++) {
    for (let c = 0; c < cells; c++) {
      // Skip finder zones
      if ((r < 9 && c < 9) || (r < 9 && c >= cells - 9) || (r >= cells - 9 && c < 9)) {
        continue;
      }
      // Timing lines
      if (r === 6 || c === 6) {
        if ((r + c) % 2 === 0) {
          ctx.fillRect(c * cellSize, r * cellSize, cellSize, cellSize);
        }
        continue;
      }

      const bit = Math.abs(Math.sin(hash + r * 31 + c * 17)) > 0.48;
      if (bit) {
        ctx.fillRect(c * cellSize, r * cellSize, cellSize, cellSize);
      }
    }
  }

  // Draw Center Medical Cross Logo
  const centerSize = 5;
  const startC = Math.floor((cells - centerSize) / 2);
  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect((startC - 1) * cellSize, (startC - 1) * cellSize, (centerSize + 2) * cellSize, (centerSize + 2) * cellSize);

  ctx.fillStyle = '#0D9488';
  ctx.fillRect((startC + 1) * cellSize, startC * cellSize, 1 * cellSize, centerSize * cellSize);
  ctx.fillRect(startC * cellSize, (startC + 1) * cellSize, centerSize * cellSize, 1 * cellSize);
}

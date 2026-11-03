import React from 'react';
import { createRoot } from 'react-dom/client';
import './style.css';

function App() {
  return <main>
    <h1>Berber Müşteri ve Gelir Takibi</h1>
    <p>İlk sürüm: müşteri, ziyaret ve gelir kayıtları.</p>
  </main>;
}

createRoot(document.getElementById('root')).render(<App />);

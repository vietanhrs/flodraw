import { AppProviders, ErrorBoundary } from '@flodraw/ui'

import { AdminDashboard } from './pages/AdminDashboard'
import './styles/admin.css'

function App() {
  return (
    <AppProviders>
      <ErrorBoundary>
        <AdminDashboard />
      </ErrorBoundary>
    </AppProviders>
  )
}

export default App

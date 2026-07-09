import { useCallback, useEffect, useMemo, useRef, useState } from 'react'

import type { LoadedFile, SaveResult } from './exporter/flodeskFile'
import { exportPageAsHtml } from './exporter/exportFile'
import { saveFlodeskFile } from './exporter/flodeskFile'
import { mapApiPageToEditorState } from './backendPageAdapter'
import {
  useEditorActions,
  useEditorDocument,
  useEditorLoadedFile,
} from './state/EditorContext'
import type { PageRecord } from '@src/types/api'
import { usePageCollaboration } from '@src/hooks/usePageCollaboration'
import { useIsMountedRef } from '@src/shared/useIsMountedRef'

interface BuildState {
  isOpen: boolean
  status: 'building' | 'done' | 'error'
  message: string
}

const INITIAL_BUILD_STATE: BuildState = {
  isOpen: false,
  status: 'building',
  message: '',
}

export const useEditorSessionController = (pageRecord: PageRecord) => {
  const isMountedRef = useIsMountedRef()
  const { page } = useEditorDocument()
  const loadedFile = useEditorLoadedFile()
  const { resetTo, setLoadedFile } = useEditorActions()
  const [feedback, setFeedback] = useState('')
  const [build, setBuild] = useState<BuildState>(INITIAL_BUILD_STATE)
  const saveTimerRef = useRef<number | null>(null)

  const loadedFileHandle = loadedFile?.handle
  const loadedFileName = loadedFile?.name

  const initialPage = useMemo(
    () => mapApiPageToEditorState(pageRecord),
    [pageRecord]
  )

  useEffect(() => {
    resetTo(initialPage)
  }, [initialPage, resetTo])

  const collaboration = usePageCollaboration({
    pageId: pageRecord.id,
    initialPage,
    currentPage: page,
    onRemotePage: resetTo,
    onFeedback: setFeedback,
    saveTimerRef,
  })

  const canUpdateState = useCallback(
    () => isMountedRef.current && typeof window !== 'undefined',
    [isMountedRef]
  )

  const handleBuild = useCallback(async () => {
    setBuild({
      isOpen: true,
      status: 'building',
      message: 'Preparing your page…',
    })

    try {
      const result = await exportPageAsHtml(page, loadedFileName)
      if (!canUpdateState()) return
      if (result.ok) {
        setBuild({
          isOpen: true,
          status: 'done',
          message: 'Your page has been exported as an HTML file.',
        })
      } else if (result.reason === 'cancelled') {
        setBuild(INITIAL_BUILD_STATE)
      }
    } catch (error) {
      if (!canUpdateState()) return
      console.error('Export failed', error)
      setBuild({
        isOpen: true,
        status: 'error',
        message: 'Something went wrong while exporting. Please try again.',
      })
    }
  }, [canUpdateState, loadedFileName, page])

  const handleSave = useCallback(async () => {
    try {
      const result: SaveResult | null = await saveFlodeskFile(
        page,
        loadedFileHandle,
        loadedFileName ?? page.title
      )
      if (!canUpdateState()) return
      if (result) {
        const nextLoadedFile: LoadedFile = {
          name: result.name,
          handle: result.handle,
          page,
        }
        setLoadedFile(nextLoadedFile)
        setFeedback('Draft saved successfully.')
      }
    } catch (error) {
      if (!canUpdateState()) return
      console.error('Save failed', error)
      setFeedback('Could not save your .flodesk file. Please try again.')
    }
  }, [canUpdateState, loadedFileHandle, loadedFileName, page, setLoadedFile])

  return {
    page,
    loadedFile,
    feedback,
    setFeedback,
    build,
    closeBuildModal: () => setBuild((state) => ({ ...state, isOpen: false })),
    handleBuild,
    handleSave,
    collaboration,
  }
}

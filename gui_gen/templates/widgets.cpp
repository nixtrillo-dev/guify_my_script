// AppComboBox implementation
void AppComboBox::showPopup() {
    QComboBox::showPopup();
    m_popupOpen = true;
    update();
}

void AppComboBox::hidePopup() {
    m_popupOpen = false;
    update();
    QComboBox::hidePopup();
}

void AppComboBox::paintEvent(QPaintEvent *event) {
    QComboBox::paintEvent(event);

    QPainter painter(this);
    const QColor arrowColor(!isEnabled() ? themeVal("#7f8c8d", "#8c959f")
                                         : themeVal("#b0b5b9", "#5f6b76"));
    drawAppComboArrow(&painter, QRect(width() - 25, 1, 24, height() - 2), m_popupOpen, arrowColor);
}

// AppDialog implementation
AppDialog::AppDialog(QWidget *parent) : QDialog(parent) {
    setWindowFlags(Qt::Dialog | Qt::FramelessWindowHint | Qt::WindowMinMaxButtonsHint);
    setAttribute(Qt::WA_StyledBackground, true);
    setMouseTracking(true);
    qApp->installEventFilter(this);

    QVBoxLayout *rootLayout = new QVBoxLayout(this);
    rootLayout->setContentsMargins(1, 1, 1, 1);
    rootLayout->setSpacing(0);

    QWidget *titleBar = new QWidget(this);
    titleBar->setObjectName("AppDialogTitleBar");
    titleBar->setFixedHeight(34);
    titleBar->installEventFilter(this);

    QHBoxLayout *titleLayout = new QHBoxLayout(titleBar);
    titleLayout->setContentsMargins(10, 3, 5, 3);
    titleLayout->setSpacing(6);

    m_titleLabel = new QLabel(titleBar);
    m_titleLabel->setObjectName("AppDialogTitleLabel");
    m_titleLabel->setAttribute(Qt::WA_TransparentForMouseEvents);
    titleLayout->addWidget(m_titleLabel);
    titleLayout->addStretch();

    QPushButton *minimizeButton = new QPushButton("—", titleBar);
    minimizeButton->setObjectName("AppDialogMinBtn");
    minimizeButton->setFixedSize(26, 24);
    connect(minimizeButton, &QPushButton::clicked, this, &QWidget::showMinimized);
    titleLayout->addWidget(minimizeButton);

    m_maxButton = new QPushButton("🗖", titleBar);
    m_maxButton->setObjectName("AppDialogMaxBtn");
    m_maxButton->setFixedSize(26, 24);
    connect(m_maxButton, &QPushButton::clicked, this, [this]() { toggleMaximized(); });
    titleLayout->addWidget(m_maxButton);

    QPushButton *closeButton = new QPushButton(QString::fromUtf8("✕"), titleBar);
    closeButton->setObjectName("AppDialogCloseBtn");
    closeButton->setFixedSize(26, 24);
    connect(closeButton, &QPushButton::clicked, this, &QDialog::reject);
    titleLayout->addWidget(closeButton);
    rootLayout->addWidget(titleBar);

    QWidget *content = new QWidget(this);
    content->setObjectName("AppDialogContent");
    m_contentLayout = new QVBoxLayout(content);
    rootLayout->addWidget(content, 1);
}

AppDialog::~AppDialog() {
    qApp->removeEventFilter(this);
}

QVBoxLayout *AppDialog::contentLayout() const {
    return m_contentLayout;
}

bool AppDialog::event(QEvent *event) {
    const bool handled = QDialog::event(event);
    if (event->type() == QEvent::WindowTitleChange && m_titleLabel) {
        m_titleLabel->setText(windowTitle());
    } else if (event->type() == QEvent::WindowStateChange && m_maxButton) {
        m_maxButton->setText(isMaximized() ? "🗗" : "🗖");
    }
    return handled;
}

bool AppDialog::eventFilter(QObject *watched, QEvent *event) {
    if (watched->objectName() == "AppDialogTitleBar") {
        if (event->type() == QEvent::ContextMenu) {
            QContextMenuEvent *contextEvent = static_cast<QContextMenuEvent*>(event);
            showWindowControlMenu(this, contextEvent->globalPos(), m_maxButton);
            event->accept();
            return true;
        }

        if (event->type() == QEvent::MouseButtonPress) {
            QMouseEvent *mouseEvent = static_cast<QMouseEvent*>(event);
            if (mouseEvent->button() == Qt::LeftButton && windowHandle()) {
                windowHandle()->startSystemMove();
                event->accept();
                return true;
            }
        }
    }

    // The app-wide frameless-window resize handler must not consume presses
    // intended for sliders. TABLE horizontal scrollbars can sit at the bottom
    // edge of the dialog, where their thumb would otherwise be treated as a
    // window-resize grip and could not be dragged.
    if (qobject_cast<QAbstractSlider*>(watched))
        return QDialog::eventFilter(watched, event);

    if (event->type() == QEvent::MouseMove) {
        QMouseEvent *mouseEvent = static_cast<QMouseEvent*>(event);
        const Qt::Edges edges = resizeEdges(mapFromGlobal(mouseEvent->globalPosition().toPoint()));
        if (edges) setCursorForEdges(edges);
        else if (cursor().shape() != Qt::ArrowCursor) setCursor(Qt::ArrowCursor);
    } else if (event->type() == QEvent::MouseButtonPress) {
        QMouseEvent *mouseEvent = static_cast<QMouseEvent*>(event);
        const Qt::Edges edges = resizeEdges(mapFromGlobal(mouseEvent->globalPosition().toPoint()));
        if (mouseEvent->button() == Qt::LeftButton && edges && windowHandle()) {
            windowHandle()->startSystemResize(edges);
            event->accept();
            return true;
        }
    }
    return QDialog::eventFilter(watched, event);
}

Qt::Edges AppDialog::resizeEdges(const QPoint &pos) const {
    if (isMaximized()) return {};

    constexpr int border = 8;
    Qt::Edges edges = {};
    if (pos.x() <= border) edges |= Qt::LeftEdge;
    if (pos.x() >= width() - border) edges |= Qt::RightEdge;
    if (pos.y() <= border) edges |= Qt::TopEdge;
    if (pos.y() >= height() - border) edges |= Qt::BottomEdge;
    return edges;
}

void AppDialog::setCursorForEdges(Qt::Edges edges) {
    if ((edges & Qt::LeftEdge) && (edges & Qt::TopEdge)) setCursor(Qt::SizeBDiagCursor);
    else if ((edges & Qt::RightEdge) && (edges & Qt::BottomEdge)) setCursor(Qt::SizeBDiagCursor);
    else if ((edges & Qt::RightEdge) && (edges & Qt::TopEdge)) setCursor(Qt::SizeFDiagCursor);
    else if ((edges & Qt::LeftEdge) && (edges & Qt::BottomEdge)) setCursor(Qt::SizeFDiagCursor);
    else if (edges & Qt::LeftEdge || edges & Qt::RightEdge) setCursor(Qt::SizeHorCursor);
    else setCursor(Qt::SizeVerCursor);
}

void AppDialog::toggleMaximized() {
    if (isMaximized()) {
        showNormal();
        m_maxButton->setText("🗖");
    } else {
        showMaximized();
        m_maxButton->setText("🗗");
    }
}

// InternalListWidget implementation
void InternalListWidget::mouseReleaseEvent(QMouseEvent *event) {
    QListWidgetItem *itm = itemAt(event->pos());
    if (itm) {
        QRect rect = visualItemRect(itm);
        // 26px provides a safe boundary to separate the checkbox from the text.
        if (event->pos().x() > rect.x() + 26) {
            itm->setCheckState(itm->checkState() == Qt::Checked ? Qt::Unchecked : Qt::Checked);
        }
    }
    QListWidget::mouseReleaseEvent(event);
}

// CheckableListWidget implementation
CheckableListWidget::CheckableListWidget(QWidget *parent) : QWidget(parent) {
    QVBoxLayout *layout = new QVBoxLayout(this);
    layout->setContentsMargins(0, 0, 0, 0);
    layout->setSpacing(6);

    searchBox = new QLineEdit(this);
    searchBox->setObjectName("CheckableSearchBox");
    searchBox->setPlaceholderText("Search options...");
    searchBox->setClearButtonEnabled(true);
    searchBox->setStyleSheet(appLineEditStyle());
    searchBox->hide();

    headerWidget = new QWidget(this);
    QHBoxLayout *headerLayout = new QHBoxLayout(headerWidget);
    headerLayout->setContentsMargins(4, 0, 4, 0);
    headerLayout->setSpacing(10);

    statusLabel = new QLabel(this);
    statusLabel->setObjectName("CheckableStatusLabel");
    statusLabel->setStyleSheet(appSubtleLabelStyle("font-size: 11px; font-weight: bold;"));

    toggleAllBtn = new QPushButton(this);
    toggleAllBtn->setCursor(Qt::PointingHandCursor);
    toggleAllBtn->setStyleSheet(QString("QPushButton { background: transparent; border: none; color: #10a37f; text-decoration: underline; font-size: 11px; padding: 0; } QPushButton:hover { color: #14c79b; } QPushButton:disabled { color: %1; text-decoration: none; }").arg(themeVal("#5a6268", "#8c959f")));

    headerLayout->addWidget(statusLabel);
    headerLayout->addStretch();
    headerLayout->addWidget(toggleAllBtn);
    headerWidget->hide();

    listWidget = new InternalListWidget(this);

    // Define the visual separator
    separatorItem = new QListWidgetItem("────────── All Options ──────────");
    separatorItem->setFlags(Qt::NoItemFlags); // Disables selection/checking to act purely as a divider
    separatorItem->setTextAlignment(Qt::AlignCenter);
    listWidget->addItem(separatorItem);

    layout->addWidget(searchBox);
    layout->addWidget(headerWidget);
    layout->addWidget(listWidget);

    // Filter Logic
    connect(searchBox, &QLineEdit::textChanged, this, [this](const QString &text) {
        for (int i = 0; i < listWidget->count(); ++i) {
            QListWidgetItem *itm = listWidget->item(i);
            if (itm == separatorItem) continue;

            bool match = itm->text().contains(text, Qt::CaseInsensitive);
            itm->setHidden(!match);
        }

        // Let updateHeader handle the separator visibility entirely
        updateHeader();
    });

    // Toggle All Button Logic
    connect(toggleAllBtn, &QPushButton::clicked, this, [this]() {
        if (isUpdating) return;
        isUpdating = true;

        int sepRow = listWidget->row(separatorItem);
        int checkedCount = sepRow;
        bool doSelectAll = (maxChecked == 0 && checkedCount == 0);

        if (doSelectAll) {
            for (int i = sepRow + 1; i < listWidget->count(); ++i) {
                QListWidgetItem *itm = listWidget->item(i);
                if (!itm->isHidden() && itm->checkState() == Qt::Unchecked) {
                    itm->setCheckState(Qt::Checked);
                    QListWidgetItem *clone = new QListWidgetItem(itm->text());
                    clone->setFlags(Qt::ItemIsUserCheckable | Qt::ItemIsEnabled);
                    clone->setCheckState(Qt::Checked);
                    listWidget->insertItem(listWidget->row(separatorItem), clone);

                    i++; // Offset the index shift caused by the insertion
                }
            }
        } else { // Deselect All
            // Uncheck bottom section
            for (int i = sepRow + 1; i < listWidget->count(); ++i) {
                listWidget->item(i)->setCheckState(Qt::Unchecked);
            }
            // Purge top section
            for(int i = listWidget->row(separatorItem) - 1; i >= 0; --i) {
                delete listWidget->takeItem(i);
            }
        }

        updateHeader();
        isUpdating = false;
    });

    // Sync Logic
    connect(listWidget, &QListWidget::itemChanged, this, [this](QListWidgetItem *item) {
        if (isUpdating || item == separatorItem) return;
        isUpdating = true;

        int sepRow = listWidget->row(separatorItem);
        int itemRow = listWidget->row(item);
        bool isTopItem = (itemRow < sepRow);
        bool checked = (item->checkState() == Qt::Checked);

        // Limit Enforcement
        if (!isTopItem && checked && maxChecked > 0) {
            int checkedCount = sepRow;
            if (radioMode && checkedCount > 0) {
                // A radio selection replaces the existing selection in one action.
                for (int i = sepRow - 1; i >= 0; --i) {
                    QListWidgetItem *clone = listWidget->takeItem(i);
                    for (int j = listWidget->row(separatorItem) + 1; j < listWidget->count(); ++j) {
                        if (listWidget->item(j)->text() == clone->text()) {
                            listWidget->item(j)->setCheckState(Qt::Unchecked);
                            break;
                        }
                    }
                    delete clone;
                }
                sepRow = listWidget->row(separatorItem);
                checkedCount = sepRow;
            }
            if (checkedCount >= maxChecked) {
                item->setCheckState(Qt::Unchecked);
                checked = false; // Revert locally
            }
        }

        QString text = item->text();

        if (isTopItem) {
            if (!checked) {
                // Turn off the corresponding item below the separator
                for (int i = listWidget->row(separatorItem) + 1; i < listWidget->count(); ++i) {
                    if (listWidget->item(i)->text() == text) {
                        listWidget->item(i)->setCheckState(Qt::Unchecked);
                        break;
                    }
                }
                delete listWidget->takeItem(itemRow); // Remove clone
            }
        } else {
            if (checked) {
                QListWidgetItem *clone = new QListWidgetItem(text);
                clone->setFlags(Qt::ItemIsUserCheckable | Qt::ItemIsEnabled);
                clone->setCheckState(Qt::Checked);
                listWidget->insertItem(listWidget->row(separatorItem), clone);
            } else {
                // Find and delete the clone above the separator
                for (int i = 0; i < listWidget->row(separatorItem); ++i) {
                    if (listWidget->item(i)->text() == text) {
                        delete listWidget->takeItem(i);
                        break;
                    }
                }
            }
        }

        updateHeader();
        isUpdating = false;
    });
}

void CheckableListWidget::updateHeader() {
    int sepRow = listWidget->row(separatorItem);
    int checkedCount = sepRow;
    int totalItems = listWidget->count() - 1 - checkedCount; // Total minus separator minus clones

    if (maxChecked > 0) {
        statusLabel->setText(QString("%1 of %2 selected").arg(checkedCount).arg(maxChecked));
    } else {
        statusLabel->setText(QString("%1 option(s) selected").arg(checkedCount));
    }

    bool hasSearch = !searchBox->text().isEmpty();

    if (hasSearch) {
        toggleAllBtn->hide();
    } else {
        toggleAllBtn->show();
        if (maxChecked > 0) {
            toggleAllBtn->setText("Deselect All");
            toggleAllBtn->setEnabled(checkedCount > 0);
        } else {
            if (checkedCount > 0) {
                toggleAllBtn->setText("Deselect All");
                toggleAllBtn->setEnabled(true);
            } else {
                toggleAllBtn->setText("Select All");
                toggleAllBtn->setEnabled(totalItems > 0);
            }
        }
    }

    headerWidget->setVisible(totalItems > 0 || checkedCount > 0);

    if (!hasSearch) {
        separatorItem->setHidden(checkedCount == 0); // Hide separator if nothing is selected
    } else {
        // Check if there are any visible clones (selected items) matching the search
        bool hasVisibleClones = false;
        for (int i = 0; i < sepRow; ++i) {
            if (!listWidget->item(i)->isHidden()) {
                hasVisibleClones = true;
                break;
            }
        }
        separatorItem->setHidden(!hasVisibleClones);
    }

    if (totalItems <= 7 && !hasSearch) {
        searchBox->hide();
    } else {
        searchBox->show();
    }
}

void CheckableListWidget::addItem(const QString &text, bool checked) {
    QListWidgetItem *item = new QListWidgetItem(text);
    item->setFlags(Qt::ItemIsUserCheckable | Qt::ItemIsEnabled);
    item->setCheckState(checked ? Qt::Checked : Qt::Unchecked);
    listWidget->addItem(item); // Native insert puts this at the bottom, below the separator

    if (checked) {
        QListWidgetItem *clone = new QListWidgetItem(text);
        clone->setFlags(Qt::ItemIsUserCheckable | Qt::ItemIsEnabled);
        clone->setCheckState(Qt::Checked);
        listWidget->insertItem(listWidget->row(separatorItem), clone);
    }
    updateHeader();
}

void CheckableListWidget::addItem(const QString &text, const QString &userData, bool checked) {
    QListWidgetItem *item = new QListWidgetItem(text, listWidget);
    item->setData(Qt::UserRole, userData); // Store your underlying alias value here
    item->setFlags(item->flags() | Qt::ItemIsUserCheckable);
    item->setCheckState(checked ? Qt::Checked : Qt::Unchecked);
}

void CheckableListWidget::clear() {
    for(int i = listWidget->count() - 1; i >= 0; --i) {
        if(listWidget->item(i) != separatorItem) {
            delete listWidget->takeItem(i); // Preserves the separator
        }
    }
    updateHeader();
}

QStringList CheckableListWidget::checkedItems() const {
    QStringList list;
    int sepRow = listWidget->row(separatorItem);
    // We only need to check the clones above the separator
    for (int i = 0; i < sepRow; ++i) {
        list << listWidget->item(i)->text();
    }
    return list;
}

QStringList CheckableListWidget::checkedItemIndexes() const {
    QStringList indexes;
    const int sepRow = listWidget->row(separatorItem);
    for (int i = sepRow + 1; i < listWidget->count(); ++i) {
        if (listWidget->item(i)->checkState() == Qt::Checked) {
            indexes << QString::number(i - sepRow - 1);
        }
    }
    return indexes;
}

void CheckableListWidget::setCheckedItems(const QStringList &items) {
    isUpdating = true;

    // 1. Purge clones
    int sepRow = listWidget->row(separatorItem);
    for(int i = sepRow - 1; i >= 0; --i) {
        delete listWidget->takeItem(i);
    }

    // 2. Iterate unselected base pool
    sepRow = listWidget->row(separatorItem); // Update row index after deletions
    for (int i = sepRow + 1; i < listWidget->count(); ++i) {
        QListWidgetItem *itm = listWidget->item(i);
        bool checked = items.contains(itm->text());
        itm->setCheckState(checked ? Qt::Checked : Qt::Unchecked);

        if (checked) {
            QListWidgetItem *clone = new QListWidgetItem(itm->text());
            clone->setFlags(Qt::ItemIsUserCheckable | Qt::ItemIsEnabled);
            clone->setCheckState(Qt::Checked);
            listWidget->insertItem(listWidget->row(separatorItem), clone);

            i++; // Offset the index shift caused by the insertion
        }
    }

    isUpdating = false;
    updateHeader();
}

bool CheckableListWidget::isValid() const {
    int checkedCount = listWidget->row(separatorItem);
    if (minChecked > 0 && checkedCount < minChecked) return false;
    if (maxChecked > 0 && checkedCount > maxChecked) return false;
    return true;
}

QRect TableHorizontalScrollBar::thumbRect() const {
    QStyleOptionSlider option;
    initStyleOption(&option);
    return style()->subControlRect(QStyle::CC_ScrollBar, &option,
                                   QStyle::SC_ScrollBarSlider, this);
}

void TableHorizontalScrollBar::mousePressEvent(QMouseEvent *event) {
    if (event->button() == Qt::LeftButton && thumbRect().contains(event->pos())) {
        m_draggingThumb = true;
        m_dragOffset = event->pos().x() - thumbRect().left();
        setTracking(true);
        setSliderDown(true);
        setProperty("tableThumbDragging", true);
        style()->unpolish(this);
        style()->polish(this);
        update();
        grabMouse();
        event->accept();
        return;
    }
    QScrollBar::mousePressEvent(event);
}

void TableHorizontalScrollBar::mouseMoveEvent(QMouseEvent *event) {
    if (m_draggingThumb) {
        updateThumbFromMouse(event->pos().x());
        event->accept();
        return;
    }
    QScrollBar::mouseMoveEvent(event);
}

void TableHorizontalScrollBar::mouseReleaseEvent(QMouseEvent *event) {
    if (m_draggingThumb && event->button() == Qt::LeftButton) {
        m_draggingThumb = false;
        if (QWidget::mouseGrabber() == this) releaseMouse();
        setSliderDown(false);
        setProperty("tableThumbDragging", false);
        style()->unpolish(this);
        style()->polish(this);
        update();
        event->accept();
        return;
    }
    QScrollBar::mouseReleaseEvent(event);
}

void TableHorizontalScrollBar::updateThumbFromMouse(int x) {
    QStyleOptionSlider option;
    initStyleOption(&option);
    const QRect groove = style()->subControlRect(QStyle::CC_ScrollBar, &option,
                                                  QStyle::SC_ScrollBarGroove, this);
    const QRect thumb = thumbRect();
    const int firstPosition = groove.left();
    const int lastPosition = groove.right() - thumb.width() + 1;
    const int travel = lastPosition - firstPosition;
    if (travel <= 0) return;
    const int position = qBound(firstPosition, x - m_dragOffset, lastPosition);
    setSliderPosition(QStyle::sliderValueFromPosition(minimum(), maximum(),
        position - firstPosition, travel, option.upsideDown));
}

TableCellDelegate::TableCellDelegate(const QJsonObject &column, QObject *parent)
    : QStyledItemDelegate(parent), m_column(column) {}

class TableStringEditor : public QPlainTextEdit {
public:
    explicit TableStringEditor(QWidget *parent = nullptr, bool enterAddsNewline = false)
        : QPlainTextEdit(parent), m_enterAddsNewline(enterAddsNewline) {
        setVerticalScrollBarPolicy(Qt::ScrollBarAsNeeded);
        setHorizontalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
        setLineWrapMode(QPlainTextEdit::WidgetWidth);
        document()->setDocumentMargin(1.0);
        setFixedHeight(fontMetrics().height() + 10);
        setStyleSheet(appLineEditStyle().replace("QLineEdit", "QPlainTextEdit"));
        connect(this, &QPlainTextEdit::textChanged, this, [this]() {
            updateHeightToContent();
        });
    }
protected:
    void resizeEvent(QResizeEvent *event) override {
        QPlainTextEdit::resizeEvent(event);
        updateHeightToContent();
    }
    void keyPressEvent(QKeyEvent *event) override {
        if (event->key() == Qt::Key_Return || event->key() == Qt::Key_Enter) {
            if (m_enterAddsNewline || event->modifiers().testFlag(Qt::AltModifier)) {
                QTextCursor cursor = textCursor(); cursor.insertText(QStringLiteral("\n")); setTextCursor(cursor);
            }
            return;
        }
        QPlainTextEdit::keyPressEvent(event);
    }
private:
    void updateHeightToContent() {
        const int lines = qMax(1, document()->blockCount());
        // Include the document margins and frame so the first line is not
        // clipped when a new paragraph is added.
        const int blockHeight = lines * fontMetrics().lineSpacing() + 22;
        const int wrappedHeight = qCeil(document()->documentLayout()->documentSize().height()) + 14;
        const int natural = qMax(blockHeight, wrappedHeight);
        const int cap = qRound(409.0 * logicalDpiY() / 72.0);
        const int target = qMin(natural, cap);
        if (height() != target) setFixedHeight(target);
    }
    bool m_enterAddsNewline = false;
};

void TableFilterHeader::paintSection(QPainter *painter, const QRect &rect, int logicalIndex) const {
    QHeaderView::paintSection(painter, rect, logicalIndex);
    if (!rect.isValid()) return;
    auto *grid = qobject_cast<QTableWidget*>(parentWidget());
    bool selectedColumn = grid && grid->currentIndex().column() == logicalIndex;
    if (grid && grid->selectionModel()) {
        for (const QModelIndex &index : grid->selectionModel()->selectedIndexes()) {
            if (index.column() == logicalIndex) { selectedColumn = true; break; }
        }
    }
    if (selectedColumn) {
        painter->save();
        painter->fillRect(rect, QColor(16, 163, 127, 105));
        painter->restore();
    }
    const int buttonWidth = qMin(22, rect.width());
    QRect buttonRect(rect.right() - buttonWidth + 1, rect.top() + 1, buttonWidth - 1, rect.height() - 2);
    const bool filtered = logicalIndex >= 0 && logicalIndex < filteredColumns.size() && filteredColumns[logicalIndex];
    const bool sorted = logicalIndex == sortedColumn;
    painter->save();
    painter->setPen(Qt::NoPen);
    painter->setBrush(filtered || sorted ? QColor("#167d68") : palette().color(QPalette::Button));
    painter->drawRect(buttonRect);
    const int cx = buttonRect.center().x(), cy = buttonRect.center().y();
    QPolygon arrow; arrow << QPoint(cx + 1, cy - 2) << QPoint(cx + 9, cy - 2) << QPoint(cx + 5, cy + 3);
    painter->setBrush(palette().color(QPalette::ButtonText));
    painter->drawPolygon(arrow);
    if (filtered) {
        QPolygon funnel;
        funnel << QPoint(cx - 8, cy - 4) << QPoint(cx - 1, cy - 4) << QPoint(cx - 4, cy)
               << QPoint(cx - 4, cy + 4) << QPoint(cx - 6, cy + 3) << QPoint(cx - 6, cy);
        painter->setBrush(QColor("#8df0d5"));
        painter->drawPolygon(funnel);
    } else if (sorted) {
        QPolygon sortArrow;
        if (sortedOrder == Qt::AscendingOrder)
            sortArrow << QPoint(cx - 7, cy + 2) << QPoint(cx - 1, cy + 2) << QPoint(cx - 4, cy - 2);
        else
            sortArrow << QPoint(cx - 7, cy - 2) << QPoint(cx - 1, cy - 2) << QPoint(cx - 4, cy + 2);
        painter->setBrush(QColor("#8df0d5"));
        painter->drawPolygon(sortArrow);
    }
    painter->restore();
}

void TableRowHeader::paintSection(QPainter *painter, const QRect &rect, int logicalIndex) const {
    QHeaderView::paintSection(painter, rect, logicalIndex);
    if (!rect.isValid()) return;
    auto *grid = qobject_cast<QTableWidget*>(parentWidget());
    if (!grid) return;
    bool selectedRow = grid->currentIndex().row() == logicalIndex;
    if (grid->selectionModel()) {
        for (const QModelIndex &index : grid->selectionModel()->selectedIndexes()) {
            if (index.row() == logicalIndex) { selectedRow = true; break; }
        }
    }
    if (selectedRow) {
        painter->save();
        painter->fillRect(rect, QColor(16, 163, 127, 105));
        painter->restore();
    }
}

void TableFilterHeader::mousePressEvent(QMouseEvent *event) {
    const int logical = logicalIndexAt(event->pos());
    if (event->button() == Qt::LeftButton && logical >= 0) {
        const int left = sectionViewportPosition(logical);
        const int width = sectionSize(logical);
        const int right = left + width;
        const int resizeHandle = style()->pixelMetric(QStyle::PM_HeaderGripMargin, nullptr, this) + 2;
        if (qAbs(event->pos().x() - left) <= resizeHandle || qAbs(event->pos().x() - right) <= resizeHandle) {
            QHeaderView::mousePressEvent(event);
            return;
        }
        if (event->pos().x() >= left + qMax(0, width - 22)) {
            if (menuHandler) menuHandler(logical, event->globalPosition().toPoint());
            event->accept();
            return;
        }
        if (auto *grid = qobject_cast<QTableWidget*>(parentWidget())) grid->selectColumn(logical);
        event->accept();
        return;
    }
    QHeaderView::mousePressEvent(event);
}

QWidget *TableCellDelegate::createEditor(QWidget *parent, const QStyleOptionViewItem &, const QModelIndex &) const {
    const QString type = m_column.value("data_type").toString().toLower();
    const bool nullable = m_column.value("nullable").toBool();
    if (type == "string") return new TableStringEditor(parent);
    if (type == "boolean") return nullptr;
    if (type == "number" && !nullable) {
        auto *editor = new QDoubleSpinBox(parent);
        bool minOK = false, maxOK = false;
        const double minimum = m_column.value("minimum").toVariant().toDouble(&minOK);
        const double maximum = m_column.value("maximum").toVariant().toDouble(&maxOK);
        editor->setRange(minOK ? minimum : -1e12, maxOK ? maximum : 1e12);
        const int decimals = m_column.value("decimal_places").toVariant().toString().toInt();
        editor->setDecimals(m_column.contains("decimal_places") && !m_column.value("decimal_places").isNull() ? decimals : 6);
        return editor;
    }
    if (type == "date" && !nullable) {
        auto *editor = new QDateEdit(parent);
        editor->setCalendarPopup(true);
        editor->setDisplayFormat("yyyy-MM-dd");
        const QDate minimum = QDate::fromString(m_column.value("minimum").toString(), "yyyy-MM-dd");
        const QDate maximum = QDate::fromString(m_column.value("maximum").toString(), "yyyy-MM-dd");
        if (minimum.isValid()) editor->setMinimumDate(minimum);
        if (maximum.isValid()) editor->setMaximumDate(maximum);
        return editor;
    }
    if (type == "time" && !nullable) {
        auto *editor = new QTimeEdit(parent);
        editor->setDisplayFormat("HH:mm:ss");
        const QTime minimum = QTime::fromString(m_column.value("minimum").toString(), "HH:mm:ss");
        const QTime maximum = QTime::fromString(m_column.value("maximum").toString(), "HH:mm:ss");
        if (minimum.isValid()) editor->setMinimumTime(minimum);
        if (maximum.isValid()) editor->setMaximumTime(maximum);
        return editor;
    }
    auto *editor = new QLineEdit(parent);
    if (type == "number") {
        auto *validator = new QDoubleValidator(editor);
        validator->setNotation(QDoubleValidator::StandardNotation);
        bool minOK = false, maxOK = false;
        const double minimum = m_column.value("minimum").toVariant().toDouble(&minOK);
        const double maximum = m_column.value("maximum").toVariant().toDouble(&maxOK);
        const int decimals = m_column.contains("decimal_places") && !m_column.value("decimal_places").isNull()
            ? m_column.value("decimal_places").toVariant().toString().toInt() : 6;
        if (minOK || maxOK) validator->setRange(minOK ? minimum : -1e12, maxOK ? maximum : 1e12, decimals);
        else validator->setDecimals(decimals);
        editor->setValidator(validator);
    } else if (type == "date") {
        editor->setValidator(new QRegularExpressionValidator(QRegularExpression("\\d{0,4}(-\\d{0,2}(-\\d{0,2})?)?"), editor));
    } else if (type == "time") {
        editor->setValidator(new QRegularExpressionValidator(QRegularExpression("\\d{0,2}(:\\d{0,2}(:\\d{0,2})?)?"), editor));
    }
    return editor;
}

void TableCellDelegate::setEditorData(QWidget *editor, const QModelIndex &index) const {
    const QString value = index.data(Qt::EditRole).toString();
    if (auto *number = qobject_cast<QDoubleSpinBox*>(editor)) number->setValue(value.toDouble());
    else if (auto *date = qobject_cast<QDateEdit*>(editor)) date->setDate(QDate::fromString(value, "yyyy-MM-dd"));
    else if (auto *time = qobject_cast<QTimeEdit*>(editor)) time->setTime(QTime::fromString(value, "HH:mm:ss"));
    else if (auto *text = qobject_cast<QLineEdit*>(editor)) text->setText(value);
    else if (auto *text = dynamic_cast<TableStringEditor*>(editor)) text->setPlainText(value);
}

void TableCellDelegate::setModelData(QWidget *editor, QAbstractItemModel *model, const QModelIndex &index) const {
    if (auto *number = qobject_cast<QDoubleSpinBox*>(editor)) model->setData(index, QString::number(number->value(), 'g', 15), Qt::EditRole);
    else if (auto *date = qobject_cast<QDateEdit*>(editor)) model->setData(index, date->date().toString("yyyy-MM-dd"), Qt::EditRole);
    else if (auto *time = qobject_cast<QTimeEdit*>(editor)) model->setData(index, time->time().toString("HH:mm:ss"), Qt::EditRole);
    else if (auto *text = qobject_cast<QLineEdit*>(editor)) model->setData(index, text->text(), Qt::EditRole);
    else if (auto *text = dynamic_cast<TableStringEditor*>(editor)) model->setData(index, text->toPlainText(), Qt::EditRole);
}

QSize TableCellDelegate::sizeHint(const QStyleOptionViewItem &option, const QModelIndex &index) const {
    QStyleOptionViewItem wrapped(option);
    if (m_wordWrap) wrapped.features |= QStyleOptionViewItem::WrapText;
    else wrapped.features &= ~QStyleOptionViewItem::WrapText;
    return QStyledItemDelegate::sizeHint(wrapped, index);
}

void TableCellDelegate::paint(QPainter *painter, const QStyleOptionViewItem &option, const QModelIndex &index) const {
    QStyleOptionViewItem wrapped(option);
    if (m_wordWrap) wrapped.features |= QStyleOptionViewItem::WrapText;
    else wrapped.features &= ~QStyleOptionViewItem::WrapText;
    QStyledItemDelegate::paint(painter, wrapped, index);
}

bool TableCellDelegate::eventFilter(QObject *object, QEvent *event) {
    if (event->type() == QEvent::KeyPress) {
        auto *key = static_cast<QKeyEvent*>(event);
        auto *grid = qobject_cast<QTableWidget*>(parent());
        const bool backward = key->key() == Qt::Key_Backtab
            || (key->key() == Qt::Key_Tab && key->modifiers().testFlag(Qt::ShiftModifier));
        const bool forward = key->key() == Qt::Key_Tab && !key->modifiers().testFlag(Qt::ShiftModifier);
        if (grid && (forward || backward)) {
            const QModelIndex index = grid->currentIndex();
            const bool atBoundary = backward
                ? index.row() == 0 && index.column() == 0
                : index.row() == grid->rowCount() - 1 && index.column() == grid->columnCount() - 1;
            if (atBoundary) {
                auto *editor = qobject_cast<QWidget*>(object);
                emit commitData(editor);
                emit closeEditor(editor, QAbstractItemDelegate::NoHint);
                if (auto *owner = dynamic_cast<TableFieldWidget*>(grid->parentWidget())) {
                    QTimer::singleShot(0, owner, [owner, forward]() { owner->moveFocusOut(forward); });
                }
                return true;
            }
        }
        if (dynamic_cast<TableStringEditor*>(object)
            && (key->key() == Qt::Key_Return || key->key() == Qt::Key_Enter)
            && !key->modifiers().testFlag(Qt::AltModifier)) {
            auto *editor = static_cast<QWidget*>(object);
            emit commitData(editor);
            emit closeEditor(editor, QAbstractItemDelegate::SubmitModelCache);
            return true;
        }
    }
    return QStyledItemDelegate::eventFilter(object, event);
}

TableFieldWidget::TableFieldWidget(const QJsonArray &schema, bool allowInsert, bool allowUpdate,
                                   bool allowDelete, int maxHeight, QWidget *parent)
    : QWidget(parent), m_schema(schema), m_allowInsert(allowInsert),
      m_allowUpdate(allowUpdate), m_allowDelete(allowDelete), m_maxHeight(qMax(1, maxHeight)) {
    m_filterValues.resize(schema.size());
    m_filterActive.resize(schema.size());
    m_wordWrapColumns.resize(schema.size());
    setProperty("isTABLE", true);
    setMaximumHeight(m_maxHeight);
    QPalette tooltipPalette = QToolTip::palette();
    tooltipPalette.setColor(QPalette::ToolTipBase, QColor(themeVal("#111820", "#ffffff")));
    tooltipPalette.setColor(QPalette::ToolTipText, QColor(themeVal("#ffffff", "#202124")));
    QToolTip::setPalette(tooltipPalette);
    auto *root = new QVBoxLayout(this);
    root->setContentsMargins(0, 0, 0, 0);
    root->setSpacing(0);
    auto *grid = new QHBoxLayout();
    grid->setContentsMargins(0, 0, 0, 0);
    grid->setSpacing(0);
    table = new QTableWidget(0, schema.size(), this);
    auto *filterHeader = new TableFilterHeader(Qt::Horizontal, table);
    filterHeader->setSectionsClickable(true);
    table->setHorizontalHeader(filterHeader);
    table->setVerticalHeader(new TableRowHeader(Qt::Vertical, table));
    filterHeader->menuHandler = [this](int column, const QPoint &position) { openColumnMenu(column, position); };
    table->setSortingEnabled(false);
    table->setHorizontalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
    table->setVerticalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
    const QString tableStyle = QString("QTableWidget { background: %1; alternate-background-color: %4; color: %2; gridline-color: %3; border: 1px solid %3; } QTableWidget::item { color: %2; border: 0px; padding: 4px; } QTableWidget::item:selected { background: #10a37f; color: #ffffff; } QHeaderView::section { background: %5; color: %2; border: 0px; border-right: 1px solid %3; border-bottom: 1px solid %3; padding: 4px 24px 4px 6px; } QTableCornerButton::section { background: %5; border: 1px solid %3; }")
        .arg(themeVal("#23272a", "#ffffff"), themeVal("#ffffff", "#202124"), themeVal("#3a3f44", "#c9d1d9"), themeVal("#2a2e32", "#f6f8fa"), themeVal("#1b1e20", "#f6f8fa"));
    table->setStyleSheet(tableStyle);
    table->setHorizontalScrollBar(new TableHorizontalScrollBar(table));
    table->horizontalScrollBar()->setStyleSheet(QString(
        "QScrollBar:horizontal { background: %1; height: 14px; margin: 0px; border: 1px solid %2; }"
        "QScrollBar::handle:horizontal { background: %3; min-width: 36px; border: 1px solid %2; border-radius: 3px; }"
        "QScrollBar::handle:horizontal:hover { background: #10a37f; }"
        "QScrollBar[tableThumbDragging=\"true\"]::handle:horizontal { background: #10a37f; }"
        "QScrollBar::add-page:horizontal, QScrollBar::sub-page:horizontal { background: %1; }"
    ).arg(themeVal("#1b1e20", "#f6f8fa"), themeVal("#3a3f44", "#c9d1d9"), themeVal("#59636b", "#aeb8c2")));
    table->setAlternatingRowColors(true);
    table->horizontalHeader()->setSectionResizeMode(QHeaderView::Interactive);
    table->horizontalHeader()->setStretchLastSection(false);
    table->setEditTriggers(QAbstractItemView::DoubleClicked | QAbstractItemView::EditKeyPressed | QAbstractItemView::AnyKeyPressed);
    connect(table, &QTableWidget::itemChanged, this, [this](QTableWidgetItem *item) {
        if (!item || item->column() < 0 || item->column() >= m_schema.size()) return;
        if (m_schema[item->column()].toObject()["data_type"].toString().toLower() == "boolean") {
            QSignalBlocker blocker(table);
            item->setText(item->checkState() == Qt::PartiallyChecked ? QString() : (item->checkState() == Qt::Checked ? "true" : "false"));
        }
        if (item->data(Qt::UserRole).toInt() == -1) {
            const bool hasInput = m_schema[item->column()].toObject()["data_type"].toString().toLower() == "boolean"
                ? item->checkState() != Qt::PartiallyChecked : !item->text().trimmed().isEmpty();
            if (hasInput) promoteNewRow(item->row());
        }
        applyFilters();
        if (m_autoFitColumns) {
            const int cap = qRound(409.0 * logicalDpiY() / 72.0);
            const int previous = table->rowHeight(item->row());
            table->resizeRowToContents(item->row());
            const int needed = table->rowHeight(item->row());
            if (needed > previous && previous < cap) table->setRowHeight(item->row(), qMin(needed, cap));
            else if (needed < previous) table->setRowHeight(item->row(), previous);
        }
        if (m_autoFitColumns) autoFitColumns();
    });
    connect(table, &QTableWidget::cellClicked, this, [this](int row, int column) {
        if (column < 0 || column >= m_schema.size() || m_schema[column].toObject().value("data_type").toString().toLower() != "boolean") return;
        QTableWidgetItem *item = table->item(row, column);
        if (!item || item->flags().testFlag(Qt::ItemIsUserCheckable)) return;
        const bool endpointRow = item->data(Qt::UserRole + 1).toBool();
        if (endpointRow && !m_allowUpdate) return;
        item->setFlags(item->flags() | Qt::ItemIsUserCheckable | Qt::ItemIsEnabled | Qt::ItemIsSelectable);
        item->setCheckState(Qt::Checked);
        item->setText("true");
    });
    table->setSelectionBehavior(QAbstractItemView::SelectItems);
    table->setSelectionMode(QAbstractItemView::ExtendedSelection);
    auto refreshSelectionHeaders = [this]() {
        syncActionSelection();
        table->horizontalHeader()->viewport()->update();
        table->verticalHeader()->viewport()->update();
    };
    connect(table->selectionModel(), &QItemSelectionModel::selectionChanged, this,
            [refreshSelectionHeaders]() { refreshSelectionHeaders(); });
    connect(table->selectionModel(), &QItemSelectionModel::currentChanged, this,
            [refreshSelectionHeaders](const QModelIndex &, const QModelIndex &) { refreshSelectionHeaders(); });
    table->installEventFilter(this);
    table->viewport()->installEventFilter(this);
    table->verticalHeader()->setSectionsClickable(true);
    connect(table->verticalHeader(), &QHeaderView::sectionClicked, this, [this](int row) {
        if (row >= 0 && row < table->rowCount()) table->selectRow(row);
    });
    if (auto *corner = table->findChild<QAbstractButton*>()) {
        corner->setToolTip("Select entire table");
        connect(corner, &QAbstractButton::clicked, table, &QTableWidget::selectAll);
    }
    for (int c = 0; c < schema.size(); ++c) {
        QString name = schema[c].toObject()["column_name"].toString();
        table->setHorizontalHeaderItem(c, new QTableWidgetItem(name));
        table->setItemDelegateForColumn(c, new TableCellDelegate(schema[c].toObject(), table));
    }
    updateHeaderIndicators();
    grid->addWidget(table, 0, Qt::AlignLeft | Qt::AlignTop);

    if (m_allowDelete || m_allowUpdate || m_allowInsert) {
        actionsTable = new QTableWidget(0, 1, this);
        actionsTable->setObjectName("TableFixedActionsColumn");
        actionsTable->setHorizontalHeaderItem(0, new QTableWidgetItem("Action"));
        actionsTable->horizontalHeader()->setSectionResizeMode(0, QHeaderView::Fixed);
        actionsTable->setColumnWidth(0, 64);
        actionsTable->setFixedWidth(66);
        actionsTable->setStyleSheet(tableStyle + " QTableWidget#TableFixedActionsColumn { border-left: 0px; } QTableWidget#TableFixedActionsColumn QHeaderView::section { padding: 4px 6px; border-left: 0px; }");
        actionsTable->setAlternatingRowColors(true);
        actionsTable->verticalHeader()->hide();
        actionsTable->setHorizontalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
        actionsTable->setVerticalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
        actionsTable->setEditTriggers(QAbstractItemView::NoEditTriggers);
        actionsTable->setSelectionMode(QAbstractItemView::NoSelection);
        grid->addWidget(actionsTable, 0, Qt::AlignLeft | Qt::AlignTop);
        connect(table->verticalScrollBar(), &QScrollBar::valueChanged, actionsTable->verticalScrollBar(), &QScrollBar::setValue);
        connect(actionsTable->verticalScrollBar(), &QScrollBar::valueChanged, table->verticalScrollBar(), &QScrollBar::setValue);
        connect(table->verticalHeader(), &QHeaderView::sectionResized, this, [this](int row, int, int size) {
            if (actionsTable && row < actionsTable->rowCount()) actionsTable->setRowHeight(row, size);
            scheduleHeightAdjustment();
        });
        connect(table->model(), &QAbstractItemModel::layoutChanged, this, [this]() { syncActionTable(); });
    }
    connect(table->horizontalHeader(), &QHeaderView::sectionResized, this, [this](int, int, int) { if (!m_inAutoFit) updateTableWidth(); });
    connect(table->verticalHeader(), &QHeaderView::geometriesChanged, this, [this]() { updateTableWidth(); });
    grid->addStretch(1);
    table->setMinimumHeight(0);
    root->addLayout(grid, 1);
    if (m_allowInsert) appendNewRow();
    updateTableWidth();
    adjustHeightToContents();
}

void TableFieldWidget::addRow(const QJsonArray &values, bool endpointRow) {
    const int row = table->rowCount();
    table->insertRow(row);
    const int id = m_nextRowId++;
    for (int c = 0; c < m_schema.size(); ++c) {
        QJsonValue value = c < values.size() ? values[c] : QJsonValue(QJsonValue::Null);
        const QString type = m_schema[c].toObject()["data_type"].toString().toLower();
        auto *item = new QTableWidgetItem();
        item->setData(Qt::UserRole, id);
        item->setData(Qt::UserRole + 1, endpointRow);
        if (type == "boolean") {
            const bool nullable = m_schema[c].toObject()["nullable"].toBool();
            const bool empty = value.isNull() || value.isUndefined();
            const Qt::CheckState state = empty
                ? (nullable ? Qt::PartiallyChecked : Qt::Unchecked)
                : (value.toBool() || value.toString().toLower() == "true" || value.toString() == "1" ? Qt::Checked : Qt::Unchecked);
            Qt::ItemFlags boolFlags = item->flags() | Qt::ItemIsEnabled | Qt::ItemIsSelectable;
            if (!empty || !nullable) boolFlags |= Qt::ItemIsUserCheckable;
            if (nullable && !empty) boolFlags |= Qt::ItemIsUserTristate;
            item->setFlags(boolFlags & ~Qt::ItemIsEditable);
            item->setCheckState(state);
            item->setText(state == Qt::PartiallyChecked ? QString() : (state == Qt::Checked ? "true" : "false"));
        } else if (value.isString()) item->setText(value.toString());
        else if (value.isDouble()) item->setText(QString::number(value.toDouble(), 'g', 15));
        else if (value.isNull() || value.isUndefined()) item->setText("");
        else { QJsonArray encodedCell; encodedCell.append(value); item->setText(QJsonDocument(encodedCell).toJson(QJsonDocument::Compact)); }
        if (endpointRow && !m_allowUpdate) item->setFlags(item->flags() & ~Qt::ItemIsEditable & ~Qt::ItemIsUserCheckable);
        { QSignalBlocker blocker(table); table->setItem(row, c, item); }
    }
}

void TableFieldWidget::appendNewRow() {
    if (!m_allowInsert || rowForId(-1) >= 0) return;
    QJsonArray emptyValues;
    for (int c = 0; c < m_schema.size(); ++c) emptyValues.append(QJsonValue(QJsonValue::Null));
    addRow(emptyValues, false);
    --m_nextRowId; // The placeholder does not consume a row id.
    const int row = table->rowCount() - 1;
    for (int c = 0; c < m_schema.size(); ++c) table->item(row, c)->setData(Qt::UserRole, -1);
    table->setVerticalHeaderItem(row, new QTableWidgetItem("(New)"));
    if (actionsTable) syncActionTable();
}

int TableFieldWidget::rowForId(int id) const {
    if (!table) return -1;
    for (int row = 0; row < table->rowCount(); ++row) {
        QTableWidgetItem *first = table->item(row, 0);
        if (first && first->data(Qt::UserRole).toInt() == id) return row;
    }
    return -1;
}

void TableFieldWidget::promoteNewRow(int row) {
    if (row < 0 || row >= table->rowCount() || !m_allowInsert) return;
    QTableWidgetItem *first = table->item(row, 0);
    if (!first || first->data(Qt::UserRole).toInt() != -1) return;
    const int newId = m_nextRowId++;
    {
        QSignalBlocker blocker(table);
        for (int column = 0; column < m_schema.size(); ++column) {
            QTableWidgetItem *item = table->item(row, column);
            if (!item) continue;
            item->setData(Qt::UserRole, newId);
            const QJsonValue defaultValue = m_schema[column].toObject().value("default");
            if (item->text().isEmpty() && !defaultValue.isNull() && !defaultValue.isUndefined()) {
                if (defaultValue.isString()) item->setText(defaultValue.toString());
                else if (defaultValue.isDouble()) item->setText(QString::number(defaultValue.toDouble(), 'g', 15));
                else if (defaultValue.isBool()) {
                    item->setFlags(item->flags() | Qt::ItemIsUserCheckable | Qt::ItemIsEnabled | Qt::ItemIsSelectable);
                    item->setCheckState(defaultValue.toBool() ? Qt::Checked : Qt::Unchecked);
                    item->setText(defaultValue.toBool() ? "true" : "false");
                }
            }
        }
        table->setVerticalHeaderItem(row, new QTableWidgetItem(QString::number(newId)));
    }
    appendNewRow();
    retallyRows();
    applyFilters();
    syncActionTable();
    if (m_autoFitColumns) autoFitColumns();
}

void TableFieldWidget::retallyRows() {
    int number = 0;
    for (int row = 0; row < table->rowCount(); ++row) {
        QTableWidgetItem *first = table->item(row, 0);
        if (!first) continue;
        if (first->data(Qt::UserRole).toInt() == -1) {
            table->setVerticalHeaderItem(row, new QTableWidgetItem("(New)"));
        } else {
            table->setVerticalHeaderItem(row, new QTableWidgetItem(QString::number(++number)));
        }
    }
}

void TableFieldWidget::deleteRowById(int id) {
    const int row = rowForId(id);
    if (row < 0 || id < 0) return;
    QTableWidgetItem *first = table->item(row, 0);
    if (first && first->data(Qt::UserRole + 1).toBool() && !m_allowDelete) return;
    if (m_allowDelete && m_confirmDelete) {
        QMessageBox box(QMessageBox::Question, "Delete row", "Delete this row?", QMessageBox::Yes | QMessageBox::Cancel, this);
        QCheckBox dontAsk("Do not show this again", &box);
        box.setCheckBox(&dontAsk);
        const bool confirmed = box.exec() == QMessageBox::Yes;
        if (dontAsk.isChecked()) m_confirmDelete = false;
        if (!confirmed) return;
    }
    table->removeRow(row);
    retallyRows();
    applyFilters();
    syncActionTable();
    if (m_autoFitColumns) autoFitColumns();
}

void TableFieldWidget::editRowById(int id) {
    const int row = rowForId(id);
    if (row < 0) return;
    QTableWidgetItem *first = table->item(row, 0);
    const bool endpointRow = first && first->data(Qt::UserRole + 1).toBool();
    if (endpointRow && !m_allowUpdate) return;
    QDialog dialog(this);
    dialog.setWindowTitle("Edit row");
    auto *layout = new QVBoxLayout(&dialog);
    layout->setContentsMargins(14, 14, 14, 12);
    layout->setSpacing(10);
    auto *form = new QFormLayout();
    form->setContentsMargins(0, 0, 0, 0);
    form->setVerticalSpacing(8);
    form->setFormAlignment(Qt::AlignTop);
    form->setLabelAlignment(Qt::AlignLeft | Qt::AlignVCenter);
    QVector<QWidget*> editors;
    for (int column = 0; column < m_schema.size(); ++column) {
        const QJsonObject spec = m_schema[column].toObject();
        const QString type = spec.value("data_type").toString().toLower();
        const QString value = table->item(row, column) ? table->item(row, column)->text() : QString();
        QWidget *editor = nullptr;
        if (type == "boolean") {
            auto *check = new QCheckBox(&dialog); check->setTristate(spec.value("nullable").toBool());
            check->setCheckState(value.isEmpty() ? Qt::PartiallyChecked : (value == "true" ? Qt::Checked : Qt::Unchecked)); editor = check;
        } else if (type == "number" && !spec.value("nullable").toBool()) {
            auto *number = new QDoubleSpinBox(&dialog); number->setDecimals(spec.value("decimal_places").toInt(6));
            number->setRange(spec.value("minimum").toDouble(-1e12), spec.value("maximum").toDouble(1e12));
            bool ok = false; const double parsed = value.toDouble(&ok); if (ok) number->setValue(parsed); editor = number;
        } else if (type == "date" && !spec.value("nullable").toBool()) {
            auto *date = new QDateEdit(&dialog); date->setCalendarPopup(true); date->setDisplayFormat("yyyy-MM-dd");
            const QDate parsed = QDate::fromString(value, "yyyy-MM-dd"); if (parsed.isValid()) date->setDate(parsed); editor = date;
        } else if (type == "time" && !spec.value("nullable").toBool()) {
            auto *time = new QTimeEdit(&dialog); time->setDisplayFormat("HH:mm:ss");
            const QTime parsed = QTime::fromString(value, "HH:mm:ss"); if (parsed.isValid()) time->setTime(parsed); editor = time;
        } else if (type == "string") {
            auto *text = new TableStringEditor(&dialog, true); text->setPlainText(value); editor = text;
        } else {
            auto *text = new QLineEdit(&dialog); text->setText(value);
            editor = text;
        }
        editor->setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Fixed);
        if (type != "string") {
            editor->setStyleSheet(QString("QLineEdit, QDoubleSpinBox, QDateEdit, QTimeEdit { background-color: %1; color: %2; border: 1px solid %3; padding: 4px; border-radius: 4px; selection-background-color: #10a37f; }")
                .arg(themeVal("#23272a", "#ffffff"), themeVal("#ffffff", "#202124"), themeVal("#3a3f44", "#c9d1d9")));
        }
        editors.append(editor);
        form->addRow(spec.value("column_name").toString().isEmpty() ? QString("Column %1").arg(column + 1) : spec.value("column_name").toString(), editor);
    }
    layout->addLayout(form);
    auto *errorText = new QLabel(&dialog); errorText->setWordWrap(true); errorText->setStyleSheet("color: #c43c3c;"); layout->addWidget(errorText);
    auto *buttons = new QDialogButtonBox(QDialogButtonBox::Save | QDialogButtonBox::Cancel, &dialog); layout->addWidget(buttons);
    QObject::connect(buttons, &QDialogButtonBox::rejected, &dialog, &QDialog::reject);
    QObject::connect(buttons, &QDialogButtonBox::accepted, &dialog, [this, &dialog, row, editors, errorText]() {
        QVector<QString> oldValues; QVector<Qt::CheckState> oldStates; QVector<Qt::ItemFlags> oldFlags; QSignalBlocker blocker(table);
        for (int c = 0; c < m_schema.size(); ++c) {
            QTableWidgetItem *item = table->item(row, c); oldValues.append(item ? item->text() : QString()); oldStates.append(item ? item->checkState() : Qt::Unchecked); oldFlags.append(item ? item->flags() : Qt::NoItemFlags);
            QString value;
            if (auto *check = qobject_cast<QCheckBox*>(editors[c])) value = check->checkState() == Qt::PartiallyChecked ? QString() : (check->isChecked() ? "true" : "false");
            else if (auto *number = qobject_cast<QDoubleSpinBox*>(editors[c])) value = QString::number(number->value(), 'g', 15);
            else if (auto *date = qobject_cast<QDateEdit*>(editors[c])) value = date->date().toString("yyyy-MM-dd");
            else if (auto *time = qobject_cast<QTimeEdit*>(editors[c])) value = time->time().toString("HH:mm:ss");
            else if (auto *text = dynamic_cast<TableStringEditor*>(editors[c])) value = text->toPlainText();
            else if (auto *text = qobject_cast<QLineEdit*>(editors[c])) value = text->text();
            if (item) {
                item->setText(value);
                if (m_schema[c].toObject().value("data_type").toString().toLower() == "boolean") {
                    if (value.isEmpty() && m_schema[c].toObject().value("nullable").toBool()) {
                        item->setFlags(item->flags() & ~Qt::ItemIsUserCheckable & ~Qt::ItemIsUserTristate);
                        item->setText(QString());
                    } else {
                        item->setFlags(item->flags() | Qt::ItemIsUserCheckable | Qt::ItemIsEnabled | Qt::ItemIsSelectable);
                        if (m_schema[c].toObject().value("nullable").toBool()) item->setFlags(item->flags() | Qt::ItemIsUserTristate);
                        item->setCheckState(value == "true" ? Qt::Checked : Qt::Unchecked);
                    }
                }
            }
        }
        const bool editingNewRow = table->item(row, 0) && table->item(row, 0)->data(Qt::UserRole).toInt() == -1;
        if (editingNewRow) for (int c = 0; c < m_schema.size(); ++c) table->item(row, c)->setData(Qt::UserRole, m_nextRowId);
        QStringList errors; rows(&errors);
        if (editingNewRow) for (int c = 0; c < m_schema.size(); ++c) table->item(row, c)->setData(Qt::UserRole, -1);
        if (!errors.isEmpty()) {
            for (int c = 0; c < m_schema.size(); ++c) if (table->item(row, c)) { table->item(row, c)->setFlags(oldFlags[c]); table->item(row, c)->setText(oldValues[c]); table->item(row, c)->setCheckState(oldStates[c]); }
            errorText->setText(errors.join("\n")); return;
        }
        dialog.accept();
    });
    dialog.setMinimumWidth(480);
    dialog.adjustSize();
    if (dialog.exec() == QDialog::Accepted) {
        if (table->item(row, 0) && table->item(row, 0)->data(Qt::UserRole).toInt() == -1) promoteNewRow(row);
        table->viewport()->update();
        if (m_autoFitColumns) autoFitColumns();
        applyFilters();
    }
}

void TableFieldWidget::syncActionTable() {
    if (!table) return;
    if (actionsTable) {
        actionsTable->clearContents();
        actionsTable->setRowCount(table->rowCount());
    }
    for (int row = 0; actionsTable && row < table->rowCount(); ++row) {
        QTableWidgetItem *first = table->item(row, 0);
        const int id = first ? first->data(Qt::UserRole).toInt() : -1;
        actionsTable->setRowHeight(row, table->rowHeight(row));
        actionsTable->setRowHidden(row, table->isRowHidden(row));
        const bool isNewRow = id == -1;
        if (id < 0 && !isNewRow) continue;
        auto *cell = new QWidget(actionsTable);
        cell->setStyleSheet(QString("background-color: %1;").arg(row % 2 ? themeVal("#2a2e32", "#f6f8fa") : themeVal("#23272a", "#ffffff")));
        auto *buttons = new QHBoxLayout(cell);
        buttons->setContentsMargins(0, 0, 0, 0);
        buttons->setSpacing(2);
        const bool endpointRow = first && first->data(Qt::UserRole + 1).toBool();
        if (m_allowUpdate || !endpointRow) {
            auto *edit = new QPushButton("✎", cell);
            edit->setFixedSize(20, 20);
            edit->setToolTip("Edit row");
            edit->setStyleSheet("QPushButton { color: #ffffff; background: #df941f; border: none; border-radius: 3px; font-size: 13px; font-weight: bold; padding: 0px; margin: 0px; } QPushButton:hover { background: #f0aa35; }");
            connect(edit, &QPushButton::clicked, this, [this, id]() { editRowById(id); });
            buttons->addWidget(edit);
        }
        if (m_allowDelete && !isNewRow) {
            auto *remove = new QPushButton("X", cell);
            remove->setFixedSize(20, 20);
            remove->setToolTip("Delete row");
            remove->setStyleSheet("QPushButton { color: #ffffff; background: #c43c3c; border: none; border-radius: 3px; font-weight: bold; font-size: 13px; padding: 0px; margin: 0px; } QPushButton:hover { background: #e04b4b; }");
            connect(remove, &QPushButton::clicked, this, [this, id]() { deleteRowById(id); });
            buttons->addWidget(remove);
        }
        buttons->addStretch(1);
        actionsTable->setCellWidget(row, 0, cell);
    }
    updateTableWidth();
    adjustHeightToContents();
    syncActionSelection();
}

void TableFieldWidget::updateTableWidth() {
    if (!table) return;
    const int rowHeaderWidth = std::max({table->verticalHeader()->width(), table->verticalHeader()->sizeHint().width(),
                                         table->fontMetrics().horizontalAdvance("(New)") + 14});
    int contentWidth = rowHeaderWidth + table->frameWidth() * 2;
    for (int column = 0; column < m_schema.size(); ++column) contentWidth += table->columnWidth(column);
    const int actionsWidth = actionsTable ? actionsTable->width() : 0;
    const int availableWidth = qMax(1, contentsRect().width() - actionsWidth);
    const int scrollExtent = style()->pixelMetric(QStyle::PM_ScrollBarExtent, nullptr, table);
    int contentHeight = table->horizontalHeader()->sizeHint().height() + table->frameWidth() * 2;
    for (int row = 0; row < table->rowCount(); ++row) {
        if (!table->isRowHidden(row)) contentHeight += table->rowHeight(row);
    }

    // A scrollbar consumes layout space even when its range is empty on some Qt styles.
    // Decide policies from the actual content dimensions so the data and Action tables
    // stay adjacent and the widget does not reserve empty scrollbar gutters.
    bool verticalOverflow = contentHeight > m_maxHeight;
    bool horizontalOverflow = false;
    for (int pass = 0; pass < 3; ++pass) {
        horizontalOverflow = contentWidth + (verticalOverflow ? scrollExtent : 0) > availableWidth;
        const bool nextVerticalOverflow = contentHeight + (horizontalOverflow ? table->horizontalScrollBar()->sizeHint().height() : 0) > m_maxHeight;
        if (nextVerticalOverflow == verticalOverflow) break;
        verticalOverflow = nextVerticalOverflow;
    }

    const Qt::ScrollBarPolicy horizontalPolicy = horizontalOverflow ? Qt::ScrollBarAsNeeded : Qt::ScrollBarAlwaysOff;
    const Qt::ScrollBarPolicy verticalPolicy = verticalOverflow ? Qt::ScrollBarAsNeeded : Qt::ScrollBarAlwaysOff;
    bool scrollbarPolicyChanged = false;
    if (table->horizontalScrollBarPolicy() != horizontalPolicy) {
        table->setHorizontalScrollBarPolicy(horizontalPolicy);
        scrollbarPolicyChanged = true;
    }
    if (table->verticalScrollBarPolicy() != verticalPolicy) {
        table->setVerticalScrollBarPolicy(verticalPolicy);
        scrollbarPolicyChanged = true;
    }
    const int desiredWidth = qMin(contentWidth + (verticalOverflow ? scrollExtent : 0), availableWidth);
    if (table->width() != desiredWidth) table->setFixedWidth(desiredWidth);
    if (scrollbarPolicyChanged) scheduleHeightAdjustment();
}

void TableFieldWidget::syncActionSelection() {
    if (!actionsTable || !table || !table->selectionModel()) return;
    for (int row = 0; row < table->rowCount() && row < actionsTable->rowCount(); ++row) {
        QWidget *cell = actionsTable->cellWidget(row, 0);
        if (!cell) continue;
        const bool selected = table->selectionModel()->isRowSelected(row, QModelIndex());
        const QString background = selected ? QStringLiteral("#10a37f")
            : (row % 2 ? themeVal("#2a2e32", "#f6f8fa") : themeVal("#23272a", "#ffffff"));
        cell->setStyleSheet(QString("background-color: %1;").arg(background));
    }
}

void TableFieldWidget::adjustHeightToContents() {
    if (!table) return;
    int desired = table->horizontalHeader()->sizeHint().height() + table->frameWidth() * 2;
    for (int row = 0; row < table->rowCount(); ++row) {
        if (!table->isRowHidden(row)) desired += table->rowHeight(row);
    }
    if (table->horizontalScrollBar()->isVisible()) desired += table->horizontalScrollBar()->sizeHint().height();
    desired = qBound(1, desired, m_maxHeight);
    if (table->height() != desired) table->setFixedHeight(desired);
    if (actionsTable && actionsTable->height() != desired) actionsTable->setFixedHeight(desired);
    if (height() != desired) setFixedHeight(desired);
}

void TableFieldWidget::scheduleHeightAdjustment() {
    if (m_heightUpdatePending) return;
    m_heightUpdatePending = true;
    QTimer::singleShot(0, this, [this]() {
        m_heightUpdatePending = false;
        adjustHeightToContents();
    });
}

void TableFieldWidget::sortByColumn(int column, Qt::SortOrder order) {
    if (column < 0 || column >= m_schema.size()) return;
    const int newRow = rowForId(-1);
    QVector<QTableWidgetItem*> newCells;
    if (newRow >= 0) {
        for (int c = 0; c < m_schema.size(); ++c) newCells.append(table->takeItem(newRow, c));
        table->removeRow(newRow);
    }
    table->sortItems(column, order);
    m_sortColumn = column;
    m_sortOrder = order;
    if (newRow >= 0) {
        const int row = table->rowCount(); table->insertRow(row);
        for (int c = 0; c < newCells.size(); ++c) table->setItem(row, c, newCells[c]);
        table->setVerticalHeaderItem(row, new QTableWidgetItem("(New)"));
    }
    updateHeaderIndicators();
    retallyRows();
    applyFilters();
    syncActionTable();
}

void TableFieldWidget::clearSorting() {
    QMap<int, QVector<QTableWidgetItem*>> originalRows;
    QVector<QTableWidgetItem*> newCells;
    for (int row = 0; row < table->rowCount(); ++row) {
        QVector<QTableWidgetItem*> cells;
        for (int c = 0; c < m_schema.size(); ++c) cells.append(table->takeItem(row, c));
        const int id = cells.isEmpty() || !cells.first() ? -1 : cells.first()->data(Qt::UserRole).toInt();
        if (id < 0) newCells = cells; else originalRows.insert(id, cells);
    }
    table->setRowCount(0);
    for (auto it = originalRows.cbegin(); it != originalRows.cend(); ++it) {
        const int row = table->rowCount(); table->insertRow(row);
        for (int c = 0; c < it.value().size(); ++c) table->setItem(row, c, it.value()[c]);
        table->setVerticalHeaderItem(row, new QTableWidgetItem(QString::number(it.key())));
    }
    if (!newCells.isEmpty()) {
        const int row = table->rowCount(); table->insertRow(row);
        for (int c = 0; c < newCells.size(); ++c) table->setItem(row, c, newCells[c]);
        table->setVerticalHeaderItem(row, new QTableWidgetItem("(New)"));
    }
    m_sortColumn = -1;
    updateHeaderIndicators();
    retallyRows();
    applyFilters();
    syncActionTable();
}

bool TableFieldWidget::hasActiveFiltersOrSorting() const {
    if (m_sortColumn >= 0) return true;
    for (bool active : m_filterActive) if (active) return true;
    return false;
}

void TableFieldWidget::clearFiltersAndSorting() {
    m_filterActive.fill(false);
    m_filterValues.clear();
    m_filterValues.resize(m_schema.size());
    clearSorting();
}

void TableFieldWidget::applyFilters() {
    for (int row = 0; row < table->rowCount(); ++row) {
        QTableWidgetItem *first = table->item(row, 0);
        const bool isNew = first && first->data(Qt::UserRole).toInt() == -1;
        bool visible = true;
        if (!isNew) {
            for (int column = 0; column < m_schema.size(); ++column) {
                if (!m_filterActive.value(column, false)) continue;
                const QString value = table->item(row, column) ? table->item(row, column)->text() : QString();
                if (!m_filterValues[column].contains(value)) { visible = false; break; }
            }
        }
        table->setRowHidden(row, !visible);
        if (actionsTable && row < actionsTable->rowCount()) actionsTable->setRowHidden(row, !visible);
    }
    adjustHeightToContents();
}

void TableFieldWidget::openColumnMenu(int column, const QPoint &globalPosition) {
    if (column < 0 || column >= m_schema.size()) return;
    QMenu menu(this);
    if (hasActiveFiltersOrSorting()) {
        auto *notice = new QLabel("Sorting and filters only change this view. They are not applied when the action runs.", &menu);
        notice->setWordWrap(true);
        notice->setMinimumWidth(250);
        notice->setMaximumWidth(300);
        notice->setStyleSheet("QLabel { color: #f0a43a; background: rgba(223, 148, 31, 35); border: 1px solid #df941f; border-radius: 4px; padding: 6px; margin: 3px; }");
        auto *noticeAction = new QWidgetAction(&menu);
        noticeAction->setDefaultWidget(notice);
        menu.addAction(noticeAction);
        menu.addSeparator();
    }
    menu.addAction("Sort Ascending", this, [this, column]() { sortByColumn(column, Qt::AscendingOrder); });
    menu.addAction("Sort Descending", this, [this, column]() { sortByColumn(column, Qt::DescendingOrder); });
    menu.addSeparator();
    auto *search = new QLineEdit(&menu);
    search->setPlaceholderText("Search items...");
    auto *searchAction = new QWidgetAction(&menu);
    searchAction->setDefaultWidget(search);
    menu.addAction(searchAction);
    auto *list = new QListWidget(&menu);
    list->setSelectionMode(QAbstractItemView::NoSelection);
    list->setMinimumWidth(240);
    list->setMaximumHeight(260);
    QStringList uniqueValues;
    for (int row = 0; row < table->rowCount(); ++row) {
        auto *first = table->item(row, 0);
        if (first && first->data(Qt::UserRole).toInt() < 0) continue;
        const QString value = table->item(row, column) ? table->item(row, column)->text() : QString();
        if (!uniqueValues.contains(value)) uniqueValues.append(value);
    }
    QStringList values = uniqueValues; values.sort(Qt::CaseInsensitive);
    const bool active = m_filterActive.value(column, false);
    for (const QString &value : values) {
        auto *item = new QListWidgetItem(value.isEmpty() ? "(Blanks)" : value, list);
        item->setData(Qt::UserRole, value);
        item->setFlags(item->flags() | Qt::ItemIsUserCheckable);
        item->setCheckState(!active || m_filterValues[column].contains(value) ? Qt::Checked : Qt::Unchecked);
    }
    auto *listAction = new QWidgetAction(&menu); listAction->setDefaultWidget(list); menu.addAction(listAction);
    QObject::connect(search, &QLineEdit::textChanged, list, [list](const QString &query) {
        for (int i = 0; i < list->count(); ++i) list->item(i)->setHidden(!list->item(i)->text().contains(query, Qt::CaseInsensitive));
    });
    menu.addAction("Select All", &menu, [list]() { for (int i = 0; i < list->count(); ++i) list->item(i)->setCheckState(Qt::Checked); });
    bool resetAll = false;
    menu.addAction("Clear all filters and sorting", &menu, [this, &resetAll]() {
        m_filterActive.fill(false); m_filterValues.clear(); m_filterValues.resize(m_schema.size()); clearSorting();
        resetAll = true;
    });
    menu.addSeparator();
    QAction *autoFit = menu.addAction("Automatically fit columns");
    autoFit->setCheckable(true); autoFit->setChecked(m_autoFitColumns);
    QObject::connect(autoFit, &QAction::toggled, this, [this](bool enabled) { m_autoFitColumns = enabled; if (enabled) autoFitColumns(); });
    menu.addAction("Auto-fit columns now", this, [this]() { autoFitColumns(true); });
    menu.addSeparator();
    QAction *wrap = menu.addAction("Wrap text in this column");
    wrap->setCheckable(true);
    if (m_wordWrapColumns.size() < m_schema.size()) m_wordWrapColumns.resize(m_schema.size());
    wrap->setChecked(m_wordWrapColumns[column]);
    QObject::connect(wrap, &QAction::toggled, this, [this, column](bool enabled) {
        m_wordWrapColumns[column] = enabled;
        if (auto *delegate = dynamic_cast<TableCellDelegate*>(table->itemDelegateForColumn(column))) delegate->setWordWrap(enabled);
        if (m_autoFitColumns) autoFitColumns();
    });
    QAction *confirmDelete = menu.addAction("Confirm before deleting rows");
    confirmDelete->setCheckable(true); confirmDelete->setChecked(m_confirmDelete);
    QObject::connect(confirmDelete, &QAction::toggled, this, [this](bool enabled) { m_confirmDelete = enabled; });
    menu.addSeparator();
    bool saveFilterChanges = true;
    auto *buttonRow = new QWidget(&menu);
    auto *buttonLayout = new QHBoxLayout(buttonRow);
    buttonLayout->setContentsMargins(6, 4, 6, 4);
    buttonLayout->addStretch(1);
    auto *cancelButton = new QPushButton("Cancel", buttonRow);
    auto *okayButton = new QPushButton("Okay", buttonRow);
    buttonLayout->addWidget(cancelButton);
    buttonLayout->addWidget(okayButton);
    auto *buttonAction = new QWidgetAction(&menu);
    buttonAction->setDefaultWidget(buttonRow);
    menu.addAction(buttonAction);
    QObject::connect(okayButton, &QPushButton::clicked, &menu, [&menu]() { menu.close(); });
    QObject::connect(cancelButton, &QPushButton::clicked, &menu, [&menu, &saveFilterChanges]() {
        saveFilterChanges = false;
        menu.close();
    });
    menu.exec(globalPosition);
    if (resetAll || !saveFilterChanges) return;
    QStringList selected; bool allSelected = true;
    for (int i = 0; i < list->count(); ++i) {
        if (list->item(i)->checkState() == Qt::Checked) selected.append(list->item(i)->data(Qt::UserRole).toString());
        else allSelected = false;
    }
    m_filterValues.resize(m_schema.size()); m_filterActive.resize(m_schema.size());
    m_filterValues[column] = selected; m_filterActive[column] = !allSelected;
    updateHeaderIndicators();
    applyFilters();
}

void TableFieldWidget::updateHeaderIndicators() {
    if (!table) return;
    auto *header = dynamic_cast<TableFilterHeader*>(table->horizontalHeader());
    if (header) {
        header->filteredColumns = m_filterActive;
        header->sortedColumn = m_sortColumn;
        header->sortedOrder = m_sortOrder;
    }
    for (int column = 0; column < m_schema.size(); ++column) {
        QString label = m_schema[column].toObject().value("column_name").toString();
        if (m_filterActive.value(column, false)) label += QStringLiteral("  •");
        if (column == m_sortColumn) label += m_sortOrder == Qt::AscendingOrder ? QStringLiteral("  ↑") : QStringLiteral("  ↓");
        if (QTableWidgetItem *item = table->horizontalHeaderItem(column)) item->setText(label);
    }
    table->horizontalHeader()->viewport()->update();
}

void TableFieldWidget::autoFitColumns(bool force) {
    if (!table || (!m_autoFitColumns && !force)) return;
    m_inAutoFit = true;
    table->resizeColumnsToContents();
    for (int c = 0; c < m_schema.size(); ++c) {
        const int headerWidth = table->horizontalHeader()->sectionSizeHint(c) + 22;
        if (table->columnWidth(c) < headerWidth) table->setColumnWidth(c, headerWidth);
    }
    m_inAutoFit = false;
    updateTableWidth();
    const int rowCap = qRound(409.0 * logicalDpiY() / 72.0);
    for (int row = 0; row < table->rowCount(); ++row) {
        const int previous = table->rowHeight(row);
        table->resizeRowToContents(row);
        const int needed = table->rowHeight(row);
        if (needed > previous && previous < rowCap) table->setRowHeight(row, qMin(needed, rowCap));
        else if (needed < previous) table->setRowHeight(row, previous);
    }
    syncActionTable();
}

void TableFieldWidget::resizeEvent(QResizeEvent *event) {
    QWidget::resizeEvent(event);
    updateTableWidth();
}

bool TableFieldWidget::eventFilter(QObject *watched, QEvent *event) {
    if ((watched == table || watched == table->viewport()) && event->type() == QEvent::KeyPress) {
        auto *key = static_cast<QKeyEvent*>(event);
        const bool backward = key->key() == Qt::Key_Backtab
            || (key->key() == Qt::Key_Tab && key->modifiers().testFlag(Qt::ShiftModifier));
        const bool forward = key->key() == Qt::Key_Tab && !key->modifiers().testFlag(Qt::ShiftModifier);
        if (forward || backward) {
            const QModelIndex index = table->currentIndex();
            const bool atBoundary = backward
                ? index.row() == 0 && index.column() == 0
                : index.row() == table->rowCount() - 1 && index.column() == table->columnCount() - 1;
            if (atBoundary) {
                moveFocusOut(forward);
                return true;
            }
        }
        if (key->key() == Qt::Key_Delete) {
            const QModelIndexList selectedRows = table->selectionModel()->selectedRows();
            if (!selectedRows.isEmpty()) {
                QVector<int> ids;
                for (const QModelIndex &index : selectedRows) {
                    QTableWidgetItem *item = table->item(index.row(), 0);
                    if (item) {
                        const int id = item->data(Qt::UserRole).toInt();
                        if (id >= 0 && !ids.contains(id)) ids.append(id);
                    }
                }
                if (ids.isEmpty()) return true;
                if (!m_allowDelete) {
                    QMessageBox::information(this, "Delete rows", QString("Row deletion is disabled. %1 selected row(s) were not deleted.").arg(ids.size()));
                    return true;
                }
                QMessageBox confirmation(QMessageBox::Question, "Delete rows",
                    QString("Delete %1 selected row(s)?").arg(ids.size()), QMessageBox::Yes | QMessageBox::Cancel, this);
                if (confirmation.exec() == QMessageBox::Yes) {
                    for (int id : ids) { const int row = rowForId(id); if (row >= 0) table->removeRow(row); }
                    retallyRows(); applyFilters(); syncActionTable();
                    if (m_autoFitColumns) autoFitColumns();
                }
                return true;
            }
            const QModelIndexList cells = table->selectionModel()->selectedIndexes();
            QModelIndexList deletableCells;
            for (const QModelIndex &index : cells) {
                if (index.column() < 0 || index.column() >= m_schema.size()) continue;
                QTableWidgetItem *item = table->item(index.row(), index.column());
                if (!item || item->data(Qt::UserRole).toInt() < 0) continue;
                if (item->flags().testFlag(Qt::ItemIsEditable) || item->flags().testFlag(Qt::ItemIsUserCheckable)
                    || (item->data(Qt::UserRole).toInt() == -1 && m_allowInsert)) deletableCells.append(index);
            }
            if (deletableCells.isEmpty()) return true;
            QMessageBox confirmation(QMessageBox::Question, "Clear cells",
                QString("Clear %1 selected cell(s)?").arg(deletableCells.size()), QMessageBox::Yes | QMessageBox::Cancel, this);
            if (confirmation.exec() == QMessageBox::Yes) {
                QSignalBlocker blocker(table);
                for (const QModelIndex &index : deletableCells) {
                    QTableWidgetItem *item = table->item(index.row(), index.column());
                    if (!item) continue;
                    if (item->flags().testFlag(Qt::ItemIsUserCheckable)) {
                        const bool nullable = m_schema[index.column()].toObject().value("nullable").toBool();
                        if (nullable) {
                            item->setFlags(item->flags() & ~Qt::ItemIsUserCheckable & ~Qt::ItemIsUserTristate);
                            item->setText(QString());
                        } else {
                            item->setCheckState(Qt::Unchecked);
                            item->setText(QStringLiteral("false"));
                        }
                    } else if (item->flags().testFlag(Qt::ItemIsEditable)) {
                        item->setText(QString());
                    }
                }
                applyFilters();
                if (m_autoFitColumns) autoFitColumns();
            }
            return true;
        }
    }
    return QWidget::eventFilter(watched, event);
}

void TableFieldWidget::moveFocusOut(bool forward) {
    QWidget *candidate = forward ? nextInFocusChain() : previousInFocusChain();
    while (candidate && candidate != this && isAncestorOf(candidate))
        candidate = forward ? candidate->nextInFocusChain() : candidate->previousInFocusChain();
    if (candidate && candidate != this && candidate->isEnabled() && candidate->isVisible()) {
        candidate->setFocus(Qt::TabFocusReason);
        return;
    }
    focusNextPrevChild(forward);
}

bool TableFieldWidget::loadRows(const QJsonValue &payload, bool endpointRows, QStringList *errors) {
    QStringList localErrors;
    if (!errors) errors = &localErrors;
    QJsonValue value = payload;
    if (value.isObject() && value.toObject().value("rows").isArray()) value = value.toObject().value("rows");
    if (!value.isArray()) {
        table->setRowCount(0);
        errors->append("Table data must be a JSON array or an object containing a rows array.");
        showErrors(*errors);
        return false;
    }
    QJsonArray rowsValue = value.toArray();
    table->setSortingEnabled(false);
    table->setRowCount(0);
    m_nextRowId = 1;
    for (int r = 0; r < rowsValue.size(); ++r) {
        QJsonArray cells;
        QJsonValue rowValue = rowsValue[r];
        if (rowValue.isArray()) {
            cells = rowValue.toArray();
        } else if (rowValue.isObject()) {
            QJsonObject object = rowValue.toObject();
            for (int columnIndex = 0; columnIndex < m_schema.size(); ++columnIndex) {
                const QJsonValue columnValue = m_schema[columnIndex];
                const QString key = columnValue.toObject()["column_name"].toString();
                cells.append(key.isEmpty() ? object.value(QString::number(columnIndex)) : object.value(key));
            }
        } else {
            if (errors) errors->append(QString("Row %1 must be an array or object.").arg(r + 1));
            continue;
        }
        if (cells.size() > m_schema.size()) {
            if (errors) errors->append(QString("Row %1 has %2 cells; the schema has %3 columns.").arg(r + 1).arg(cells.size()).arg(m_schema.size()));
            continue;
        }
        addRow(cells, endpointRows);
    }
    table->setSortingEnabled(false);
    if (m_allowInsert) appendNewRow();
    syncActionTable();
    QStringList validationErrors;
    rows(&validationErrors);
    validationErrors.append(*errors);
    if (!validationErrors.isEmpty()) {
        table->setRowCount(0);
        showErrors(validationErrors);
        *errors = validationErrors;
        return false;
    }
    applyFilters();
    if (m_autoFitColumns) autoFitColumns();
    retallyRows();
    return true;
}

void TableFieldWidget::showErrors(const QStringList &errors) {
    QDialog errorDialog(this);
    errorDialog.setWindowTitle("Table data validation errors");
    QVBoxLayout errorLayout(&errorDialog);
    QTextEdit errorLog(&errorDialog);
    errorLog.setReadOnly(true);
    errorLog.setPlainText(errors.join("\n"));
    errorLayout.addWidget(&errorLog);
    QPushButton closeButton("Close", &errorDialog);
    errorLayout.addWidget(&closeButton);
    QObject::connect(&closeButton, &QPushButton::clicked, &errorDialog, &QDialog::accept);
    errorDialog.resize(560, 320);
    errorDialog.exec();
}

QJsonArray TableFieldWidget::rows(QStringList *errors) const {
    struct Row { int id; QJsonArray values; };
    QVector<Row> output;
    for (int r = 0; r < table->rowCount(); ++r) {
        auto *first = table->item(r, 0);
        if (!first) continue;
        const int id = first->data(Qt::UserRole).toInt();
        if (id < 0) continue;
        QJsonArray values;
        for (int c = 0; c < m_schema.size(); ++c) {
            const QJsonObject column = m_schema[c].toObject();
            QTableWidgetItem *item = table->item(r, c);
            const QString rawText = item ? item->text() : QString();
            const QString text = rawText.trimmed();
            const QString type = column["data_type"].toString().toLower();
            const int rowNumber = r + 1;
            if (text.isEmpty()) {
                if (!column["nullable"].toBool()) {
                    if (errors) errors->append(QString("Row %1, column %2 is required.").arg(rowNumber).arg(c + 1));
                    values.append(QJsonValue(QJsonValue::Null));
                } else values.append(QJsonValue(QJsonValue::Null));
                continue;
            }
            if (type == "string") {
                bool minOK = false, maxOK = false;
                const int minimum = column.value("minimum").toVariant().toInt(&minOK);
                const int maximum = column.value("maximum").toVariant().toInt(&maxOK);
                if (minOK && rawText.size() < minimum && errors) errors->append(QString("Row %1, column %2 must contain at least %3 characters.").arg(rowNumber).arg(c + 1).arg(minimum));
                if (maxOK && rawText.size() > maximum && errors) errors->append(QString("Row %1, column %2 must contain at most %3 characters.").arg(rowNumber).arg(c + 1).arg(maximum));
                values.append(rawText);
            }
            else if (type == "boolean") values.append(item && item->checkState() == Qt::Checked);
            else if (type == "number") {
                bool ok = false; double number = text.toDouble(&ok);
                if (!ok) { if (errors) errors->append(QString("Row %1, column %2 must be a number.").arg(rowNumber).arg(c + 1)); values.append(QJsonValue(QJsonValue::Null)); }
                else {
                    bool minOK = false, maxOK = false;
                    const double minimum = column.value("minimum").toVariant().toDouble(&minOK);
                    const double maximum = column.value("maximum").toVariant().toDouble(&maxOK);
                    if (minOK && number < minimum && errors) errors->append(QString("Row %1, column %2 must be at least %3.").arg(rowNumber).arg(c + 1).arg(minimum));
                    if (maxOK && number > maximum && errors) errors->append(QString("Row %1, column %2 must be at most %3.").arg(rowNumber).arg(c + 1).arg(maximum));
                    const int decimals = column.value("decimal_places").toVariant().toString().toInt();
                    if (decimals >= 0 && column.contains("decimal_places") && !column.value("decimal_places").isNull()) {
                        const int dot = text.indexOf('.');
                        if (dot >= 0 && text.size() - dot - 1 > decimals && errors) errors->append(QString("Row %1, column %2 allows at most %3 decimal places.").arg(rowNumber).arg(c + 1).arg(decimals));
                    }
                    values.append(number);
                }
            } else if (type == "date") {
                QDate date = QDate::fromString(text, "yyyy-MM-dd");
                if (!date.isValid() && errors) errors->append(QString("Row %1, column %2 must be a date in YYYY-MM-DD format.").arg(rowNumber).arg(c + 1));
                QDate minDate = QDate::fromString(column.value("minimum").toString(), "yyyy-MM-dd");
                QDate maxDate = QDate::fromString(column.value("maximum").toString(), "yyyy-MM-dd");
                if (date.isValid() && minDate.isValid() && date < minDate && errors) errors->append(QString("Row %1, column %2 must be on or after %3.").arg(rowNumber).arg(c + 1).arg(minDate.toString("yyyy-MM-dd")));
                if (date.isValid() && maxDate.isValid() && date > maxDate && errors) errors->append(QString("Row %1, column %2 must be on or before %3.").arg(rowNumber).arg(c + 1).arg(maxDate.toString("yyyy-MM-dd")));
                values.append(text);
            } else if (type == "time") {
                QTime time = QTime::fromString(text, "HH:mm:ss");
                if (!time.isValid() && errors) errors->append(QString("Row %1, column %2 must be a time in HH:MM:SS format.").arg(rowNumber).arg(c + 1));
                QTime minTime = QTime::fromString(column.value("minimum").toString(), "HH:mm:ss");
                QTime maxTime = QTime::fromString(column.value("maximum").toString(), "HH:mm:ss");
                if (time.isValid() && minTime.isValid() && time < minTime && errors) errors->append(QString("Row %1, column %2 must be at or after %3.").arg(rowNumber).arg(c + 1).arg(minTime.toString("HH:mm:ss")));
                if (time.isValid() && maxTime.isValid() && time > maxTime && errors) errors->append(QString("Row %1, column %2 must be at or before %3.").arg(rowNumber).arg(c + 1).arg(maxTime.toString("HH:mm:ss")));
                values.append(text);
            }
        }
        output.append({id, values});
    }
    std::sort(output.begin(), output.end(), [](const Row &a, const Row &b) { return a.id < b.id; });
    QJsonArray result;
    for (const Row &row : output) result.append(row.values);
    return result;
}

bool TableFieldWidget::hasRows() const {
    if (!table) return false;
    for (int row = 0; row < table->rowCount(); ++row) if (table->item(row, 0) && table->item(row, 0)->data(Qt::UserRole).toInt() >= 0) return true;
    return false;
}
